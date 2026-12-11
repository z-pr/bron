package handler

import (
	"context"
	"net/http"
	"strings"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
)

type RefundService interface {
	GetUserRefund(context.Context, uuid.UUID, uuid.UUID) (domain.Refund, error)
	GetRefund(context.Context, uuid.UUID) (domain.Refund, error)
	GetRefundByBookingID(context.Context, uuid.UUID) (domain.Refund, error)

	GetRefundsByUserID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.Refund, error)

	GetRefundsByAccountID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.Refund, error)

	GetRefunds(context.Context, uint64, uint64) ([]domain.Refund, error)
}

func RegisterUserRefundHandler(
	s RefundService,
	r chi.Router,
	accessSecret string,
	revoker router.RevocationChecker,
) {
	r.Route("/me/refunds", func(r chi.Router) {
		r.Use(router.Auth(accessSecret, revoker))
		r.Use(router.RequireRole(domain.RoleUser))

		r.Get("/", listMeRefunds(s))
		r.Get("/{id}", getMeRefundByID(s))
	})
}

func RegisterStaffRefundHandler(
	s RefundService,
	r chi.Router,
	accessSecret string,
	revoker router.RevocationChecker,
) {
	r.Group(func(r chi.Router) {
		r.Use(router.Auth(accessSecret, revoker))
		r.Use(router.RequireRole(domain.RoleAdmin, domain.RoleManager))

		r.Get("/refunds", listStaffRefunds(s))
		r.Get("/refunds/{id}", getStaffRefundByID(s))
		r.Get("/refunds/users/{id}", listStaffUserRefunds(s))
		r.Get("/refunds/accounts/{id}", listStaffAccountRefunds(s))
	})
}

func listMeRefunds(s RefundService) http.HandlerFunc {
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

		refunds, err := s.GetRefundsByUserID(ctx, uID, offset, limit)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if refunds == nil {
			refunds = []domain.Refund{}
		}

		writeJSON(w, r, refunds)
	}
}

func getMeRefundByID(s RefundService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		id, fe := parseURLUUID(r, "id", msgRefundIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		rf, err := s.GetUserRefund(ctx, id, uID)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, rf)
	}
}

func listStaffRefunds(s RefundService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		rawBookingID := strings.TrimSpace(first(q, "booking_id"))
		rawUserID := strings.TrimSpace(first(q, "user_id"))
		rawAccountID := strings.TrimSpace(first(q, "account_id"))

		if rawBookingID != "" {
			if rawUserID != "" || rawAccountID != "" ||
				first(q, "limit") != "" || first(q, "offset") != "" {
				writeError(w, r, invalidFields(FieldError{
					"booking_id",
					codeConflictingParams,
					"Параметр booking_id не сочетается с user_id, account_id, limit и offset",
				}))
				return
			}

			bookingID, err := parseID(rawBookingID)
			if err != nil {
				writeError(
					w,
					r,
					invalidFields(*fieldInvalid("booking_id", codeInvalidUUID,
						"booking_id должен быть UUID")),
				)
				return
			}

			ctx, cancel := callContext(r)
			defer cancel()

			rf, err := s.GetRefundByBookingID(ctx, bookingID)
			if err != nil {
				writeError(w, r, err)
				return
			}

			writeJSON(w, r, rf)
			return
		}

		offset, limit, fields := parsePage(q)

		if rawUserID != "" && rawAccountID != "" {
			fields = append(fields, FieldError{
				"user_id", codeConflictingParams,
				"Параметр user_id не сочетается с account_id",
			})
		}

		var (
			userID    uuid.UUID
			accountID uuid.UUID
		)

		if rawUserID != "" {
			id, err := parseID(rawUserID)
			if err != nil {
				fields = append(
					fields,
					*fieldInvalid("user_id", codeInvalidUUID,
						"user_id должен быть UUID"),
				)
			} else {
				userID = id
			}
		}

		if rawAccountID != "" {
			id, err := parseID(rawAccountID)
			if err != nil {
				fields = append(
					fields,
					*fieldInvalid("account_id", codeInvalidUUID,
						"account_id должен быть UUID"),
				)
			} else {
				accountID = id
			}
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		var (
			refunds []domain.Refund
			err     error
		)

		switch {
		case rawUserID != "":
			refunds, err = s.GetRefundsByUserID(ctx, userID, offset, limit)
		case rawAccountID != "":
			refunds, err = s.GetRefundsByAccountID(
				ctx,
				accountID,
				offset,
				limit,
			)
		default:
			refunds, err = s.GetRefunds(ctx, offset, limit)
		}

		if err != nil {
			writeError(w, r, err)
			return
		}

		if refunds == nil {
			refunds = []domain.Refund{}
		}

		writeJSON(w, r, refunds)
	}
}

func getStaffRefundByID(s RefundService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", msgRefundIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		rf, err := s.GetRefund(ctx, id)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, rf)
	}
}

func listStaffUserRefunds(s RefundService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", msgUserIDUUID)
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

		refunds, err := s.GetRefundsByUserID(ctx, id, offset, limit)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if refunds == nil {
			refunds = []domain.Refund{}
		}

		writeJSON(w, r, refunds)
	}
}

func listStaffAccountRefunds(s RefundService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", msgAccountIDUUID)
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

		refunds, err := s.GetRefundsByAccountID(ctx, id, offset, limit)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if refunds == nil {
			refunds = []domain.Refund{}
		}

		writeJSON(w, r, refunds)
	}
}
