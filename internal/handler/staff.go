package handler

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
)

type StaffAuthService interface {
	StaffLogin(
		context.Context,
		netip.Addr,
		string,
		string,
	) (domain.TokenResponse, error)

	Refresh(context.Context, string) (domain.TokenResponse, error)

	RevokeSession(context.Context, uuid.UUID, string) error
}

type StaffService interface {
	CreateStaff(
		context.Context,
		domain.StaffCreate,
	) (domain.ActivationLinkCreated, error)

	GetStaffByID(context.Context, uuid.UUID) (domain.StaffSafe, error)
	GetStaffByLogin(context.Context, string) (domain.StaffSafe, error)
	GetStaff(
		context.Context,
		uint64,
		uint64,
		[]domain.StaffKind,
	) ([]domain.StaffSafe, error)

	UpdatePassword(context.Context, uuid.UUID, string) error
	BlockStaff(context.Context, uuid.UUID) error
	UnblockStaff(context.Context, uuid.UUID) error
}

type StaffUserService interface {
	GetUserByIDPurge(context.Context, uuid.UUID) (domain.UserSafe, error)
	GetUsers(context.Context, uint64, uint64) ([]domain.UserSafe, error)

	GetAccountBalanceByUserID(context.Context, uuid.UUID) (float64, error)
	GetAccounts(context.Context, uint64, uint64) ([]domain.Account, error)

	GetTopUp(context.Context, uuid.UUID) (domain.TopUp, error)
	GetTopUpsByUserID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.TopUp, error)
	GetTopUpsByAccountID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.TopUp, error)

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
}

type staffLoginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

type staffCreateRequest struct {
	Login     string  `json:"login"`
	FirstName string  `json:"first_name"`
	LastName  *string `json:"last_name"`
}

type accountBalanceResponse struct {
	Balance float64 `json:"balance"`
}

func MountStaff(
	r chi.Router,
	auth StaffAuthService,
	staff StaffService,
	users StaffUserService,
	links ActivationLinkService,
	activities StaffActivityService,
	accessSecret string,
) {
	r.Route("/staff", func(r chi.Router) {
		RegisterStaffHandler(auth, staff, users, r, accessSecret)
		RegisterActivationLinkHandler(links, r, accessSecret)
		RegisterStaffActivityHandler(activities, r, accessSecret)
	})
}

func RegisterStaffHandler(
	auth StaffAuthService,
	staff StaffService,
	users StaffUserService,
	r chi.Router,
	accessSecret string,
) {
	r.Route("/auth", func(r chi.Router) {
		r.Post("/login", staffLogin(auth))
		r.Post("/refresh", staffRefresh(auth))
		r.With(
			router.Auth(accessSecret),
			router.RequireRole(domain.RoleAdmin, domain.RoleManager),
		).Get("/logout", staffLogout(auth))
	})

	r.Group(func(r chi.Router) {
		r.Use(router.Auth(accessSecret))
		r.Use(router.RequireRole(domain.RoleAdmin, domain.RoleManager))

		r.Route("/me", func(r chi.Router) {
			r.Get("/", getStaffMe(staff))
			r.Put("/password", updateStaffPassword(staff))
		})

		r.Route("/users", func(r chi.Router) {
			r.Get("/", listUsers(users))
			r.Get("/{id}", getUserByID(users))
			r.Get("/{id}/account", getUserAccount(users))
			r.Get("/{id}/top-ups", listUserTopUps(users))
			r.Get("/{id}/sessions", listUserSessions(users))
		})

		r.Route("/accounts", func(r chi.Router) {
			r.Get("/", listAccounts(users))
			r.Get("/{id}/top-ups", listAccountTopUps(users))
		})

		r.Route("/top-ups", func(r chi.Router) {
			r.Get("/{id}", getTopUpByID(users))
		})
	})

	r.Group(func(r chi.Router) {
		r.Use(router.Auth(accessSecret))
		r.Use(router.RequireRole(domain.RoleAdmin))

		r.Post("/", createStaff(staff))
		r.Get("/", listStaff(staff))
		r.Get("/{id}", getStaffByID(staff))
		r.Post("/{id}/block", blockStaff(staff))
		r.Post("/{id}/unblock", unblockStaff(staff))
	})
}

func staffLogin(s StaffAuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req staffLoginRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var fields []FieldError

		login, fe := validLogin(req.Login)
		if fe != nil {
			fields = append(fields, *fe)
		}

		if fe := validPassword("password", req.Password); fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		tr, err := s.StaffLogin(ctx, clientIP(r), login, req.Password)
		if err != nil {
			writeError(w, r, maskStaffLoginFailure(err))
			return
		}

		writeJSON(w, r, tr)
	}
}

func staffRefresh(s StaffAuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserRefreshRequest
		if !decodeBody(w, r, &req) {
			return
		}

		token := strings.TrimSpace(req.Refresh)
		if token == "" {
			writeError(w, r, invalidFields(*fieldRequired("refresh_token",
				"Укажите refresh_token.")))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		tr, err := s.Refresh(ctx, token)
		if err != nil {
			writeError(w, r, refreshFailure(err))
			return
		}

		writeJSON(w, r, tr)
	}
}

func staffLogout(s StaffAuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		refTok := strings.TrimSpace(r.Header.Get("Refresh-Token"))
		if refTok == "" {
			writeError(w, r, invalidFields(*fieldRequired("Refresh-Token",
				"Укажите заголовок Refresh-Token с токеном выхода.")))
			return
		}

		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.RevokeSession(ctx, uID, refTok); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func getStaffMe(s StaffService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		st, err := s.GetStaffByID(ctx, uID)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, st)
	}
}

func updateStaffPassword(s StaffService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		var up domain.UserUpdatePassword
		if !decodeBody(w, r, &up) {
			return
		}

		if fe := validPassword("new_password", up.NewPassword); fe != nil {
			writeError(w, r, invalidFields(*fe))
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

func listUsers(s StaffUserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		offset, limit, fields := parsePage(r.URL.Query())
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		users, err := s.GetUsers(ctx, offset, limit)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if users == nil {
			users = []domain.UserSafe{}
		}

		writeJSON(w, r, users)
	}
}

func getUserByID(s StaffUserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id пользователя должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		u, err := s.GetUserByIDPurge(ctx, id)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, u)
	}
}

func getUserAccount(s StaffUserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id пользователя должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		bal, err := s.GetAccountBalanceByUserID(ctx, id)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, accountBalanceResponse{Balance: bal})
	}
}

func listUserTopUps(s StaffUserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id пользователя должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		offset, limit, fields := parsePage(r.URL.Query())
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		tps, err := s.GetTopUpsByUserID(ctx, id, offset, limit)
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

func listUserSessions(s StaffUserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, fe := parseURLUUID(r, "id", "id пользователя должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		q := r.URL.Query()

		if raw := first(q, "id"); raw != "" {
			if first(q, "limit") != "" || first(q, "offset") != "" {
				writeError(w, r, invalidFields(FieldError{
					"id", "conflicting_params",
					"Параметр id не сочетается с limit и offset.",
				}))
				return
			}

			sessID, err := parseID(raw)
			if err != nil {
				writeError(w, r, invalidFields(FieldError{
					"id", "invalid_uuid",
					"id сеанса должен быть UUID.",
				}))
				return
			}

			ctx, cancel := callContext(r)
			defer cancel()
			ses, err := s.GetSession(ctx, sessID, userID)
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
		sess, err := s.GetUserSessionsPurge(ctx, userID, offset, limit)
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

func listAccounts(s StaffUserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		offset, limit, fields := parsePage(r.URL.Query())
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		accs, err := s.GetAccounts(ctx, offset, limit)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if accs == nil {
			accs = []domain.Account{}
		}

		writeJSON(w, r, accs)
	}
}

func listAccountTopUps(s StaffUserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id счёта должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		offset, limit, fields := parsePage(r.URL.Query())
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		tps, err := s.GetTopUpsByAccountID(ctx, id, offset, limit)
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

func getTopUpByID(s StaffUserService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id пополнения должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		tp, err := s.GetTopUp(ctx, id)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, tp)
	}
}

func createStaff(s StaffService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req staffCreateRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var fields []FieldError

		login, fe := validLogin(req.Login)
		if fe != nil {
			fields = append(fields, *fe)
		}

		firstName, fe := validNameField("first_name", req.FirstName)
		if fe != nil {
			fields = append(fields, *fe)
		}

		var lastName *string
		if req.LastName != nil {
			ln, fe := validNameField("last_name", *req.LastName)
			if fe != nil {
				fields = append(fields, *fe)
			} else {
				lastName = &ln
			}
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		created, err := s.CreateStaff(ctx, domain.StaffCreate{
			Login:     login,
			FirstName: firstName,
			LastName:  lastName,
		})
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, created)
	}
}

func listStaff(s StaffService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		if raw := first(q, "login"); raw != "" {
			if first(q, "limit") != "" || first(q, "offset") != "" ||
				first(q, "status") != "" {
				writeError(w, r, invalidFields(FieldError{
					"login", "conflicting_params",
					"Параметр login не сочетается с limit, offset и status.",
				}))
				return
			}

			login, fe := validLogin(raw)
			if fe != nil {
				writeError(w, r, invalidFields(*fe))
				return
			}

			ctx, cancel := callContext(r)
			defer cancel()
			st, err := s.GetStaffByLogin(ctx, login)
			if err != nil {
				writeError(w, r, err)
				return
			}

			writeJSON(w, r, st)
			return
		}

		offset, limit, fields := parsePage(q)
		kinds, kindFields := parseStaffKinds(q)
		fields = append(fields, kindFields...)
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		staff, err := s.GetStaff(ctx, offset, limit, kinds)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if staff == nil {
			staff = []domain.StaffSafe{}
		}

		writeJSON(w, r, staff)
	}
}

func parseStaffKinds(q map[string][]string) ([]domain.StaffKind, []FieldError) {
	raw := q["status"]
	if len(raw) == 0 {
		return domain.StaffAll, nil
	}

	kinds := make([]domain.StaffKind, 0, len(raw))
	for _, s := range raw {
		switch k := domain.StaffKind(strings.TrimSpace(s)); k {
		case domain.StaffPending, domain.StaffActivated, domain.StaffBlocked:
			kinds = append(kinds, k)
		default:
			return nil, []FieldError{*fieldInvalid("status", "invalid_value",
				"Допустимые статусы сотрудника: pending, activated, blocked.")}
		}
	}

	return kinds, nil
}

func getStaffByID(s StaffService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id сотрудника должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		st, err := s.GetStaffByID(ctx, id)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, st)
	}
}

func blockStaff(s StaffService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id сотрудника должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.BlockStaff(ctx, id); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func unblockStaff(s StaffService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id сотрудника должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.UnblockStaff(ctx, id); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}
