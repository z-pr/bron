package handler

import (
	"context"
	"net/http"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
)

type MeService interface {
	GetUserByIDPurge(context.Context, uuid.UUID) (domain.UserSafe, error)
	UpdatePassword(context.Context, uuid.UUID, string) error
	UpdateUserPurge(context.Context, uuid.UUID, domain.UserUpdate) error
	DeleteUserPurge(context.Context, uuid.UUID) error

	GetSession(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (domain.SessionList, error)

	GetUserSessionsPurge(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.SessionList, error)

	GetUserAccount(context.Context, uuid.UUID) (domain.AccountSafe, error)
	TopUpAccountBalanceByUserID(context.Context, uuid.UUID, float64) error

	GetUserTopUp(context.Context, uuid.UUID, uuid.UUID) (domain.TopUp, error)

	GetTopUpsByUserID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.TopUp, error)
}

func RegisterMeHandler(
	s MeService,
	r chi.Router,
	accessSecret string,
	revoker router.RevocationChecker,
) {
	r.Route("/me", func(r chi.Router) {
		r.Use(router.Auth(accessSecret, revoker))
		r.Use(router.RequireRole(domain.RoleUser))

		r.Get("/", getMe(s))
		r.Put("/", updateMe(s))
		r.Delete("/", deleteMe(s))

		r.Route("/password", func(r chi.Router) {
			r.Put("/", updatePassword(s))
		})

		r.Route("/sessions", func(r chi.Router) {
			r.Get("/", getSessions(s))
		})

		r.Get("/account", getMeAccount(s))

		r.Route("/top-ups", func(r chi.Router) {
			r.Get("/", listMeTopUps(s))
			r.Post("/", topUpMe(s))
			r.Get("/{id}", getMeTopUpByID(s))
		})
	})
}

type topUpRequest struct {
	Amount float64 `json:"amount" validate:"gt=0,lte=500"`
}

func claimsOf(r *http.Request) (uuid.UUID, bool) {
	claims, ok := router.ClaimsFromContext(r.Context())
	if !ok || claims == nil {
		return uuid.Nil(), false
	}

	id, err := parseID(claims.Subject)
	if err != nil {
		return uuid.Nil(), false
	}

	return id, true
}

func jtiOf(r *http.Request) string {
	claims, ok := router.ClaimsFromContext(r.Context())
	if !ok || claims == nil {
		return ""
	}
	return claims.ID
}

func getMe(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		user, err := s.GetUserByIDPurge(ctx, uID)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, user)
	}
}

func updateMe(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		var uu domain.UserUpdate
		if !decodeAndValidateUpdate(w, r, &uu) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.UpdateUserPurge(ctx, uID, uu); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func deleteMe(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.DeleteUserPurge(ctx, uID); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func updatePassword(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		var up domain.UserUpdatePassword
		if !decodeAndValidate(w, r, &up) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.UpdatePassword(ctx, uID, up.NewPassword); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func getSessions(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		q := r.URL.Query()

		if raw := first(q, "id"); raw != "" {
			if first(q, "limit") != "" || first(q, "offset") != "" {
				writeError(w, r, invalidFields(FieldError{
					"id", codeConflictingParams,
					msgIDConflictsPage,
				}))
				return
			}

			id, err := uuid.Parse(raw)
			if err != nil {
				writeError(w, r, invalidFields(FieldError{
					"id", codeInvalidUUID,
					msgSessionIDUUID,
				}))
				return
			}

			ctx, cancel := callContext(r)
			defer cancel()

			ses, err := s.GetSession(ctx, id, uID)
			if err != nil {
				writeError(w, r, err)
				return
			}

			writeJSON(w, r, ses)
			return
		}

		offset, limit, fields := parsePage(q)
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		sess, err := s.GetUserSessionsPurge(ctx, uID, offset, limit)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if sess == nil {
			sess = []domain.SessionList{}
		}

		writeJSON(w, r, sess)
	}
}

func getMeAccount(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		acc, err := s.GetUserAccount(ctx, uID)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, acc)
	}
}

func topUpMe(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		var req topUpRequest
		if !decodeAndValidate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.TopUpAccountBalanceByUserID(
			ctx,
			uID,
			req.Amount,
		); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func listMeTopUps(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		offset, limit, fields := parsePage(r.URL.Query())
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		tps, err := s.GetTopUpsByUserID(ctx, uID, offset, limit)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if tps == nil {
			tps = []domain.TopUp{}
		}

		writeJSON(w, r, tps)
	}
}

func getMeTopUpByID(s MeService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		id, fe := parseURLUUID(r, "id", msgTopUpIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		tp, err := s.GetUserTopUp(ctx, id, uID)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, tp)
	}
}
