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

type ActivationLinkService interface {
	CreateActivationLink(
		context.Context,
		uuid.UUID,
	) (domain.ActivationLinkCreated, error)
	ActivateLink(
		context.Context,
		netip.Addr,
		uuid.UUID,
		string,
		string,
		string,
	) (domain.TokenResponse, error)

	GetStaffActivationLinks(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
		[]domain.ActivationLinkStatus,
	) ([]domain.ActivationLink, error)

	GetStaffActivationLink(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (domain.ActivationLink, error)

	RevokeActivationLink(context.Context, uuid.UUID, uuid.UUID) error
	RevokeActivationLinks(context.Context, uuid.UUID) error
}

type activateLinkRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

func RegisterActivationLinkHandler(
	s ActivationLinkService,
	r chi.Router,
	accessSecret string,
) {
	r.Route("/activation-links", func(r chi.Router) {
		r.Post("/activate/{id}", activateLink(s))

		r.Group(func(r chi.Router) {
			r.Use(router.Auth(accessSecret))
			r.Use(router.RequireRole(domain.RoleAdmin))

			r.Get("/{staff_id}", getStaffActivationLinks(s))
			r.Post("/{staff_id}", createActivationLink(s))
			r.Delete("/{staff_id}", revokeStaffActivationLinks(s))
			r.Delete("/{staff_id}/{id}", revokeStaffActivationLink(s))
		})
	})
}

func activateLink(s ActivationLinkService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var fields []FieldError

		id, fe := parseURLUUID(r, "id", "id ссылки активации должен быть UUID.")
		if fe != nil {
			fields = append(fields, *fe)
		}

		secret := strings.TrimSpace(first(r.URL.Query(), "secret"))
		if secret == "" {
			fields = append(
				fields,
				*fieldRequired("secret", "Укажите секрет ссылки активации."),
			)
		}

		var req activateLinkRequest
		if !decodeBody(w, r, &req) {
			return
		}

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
		tr, err := s.ActivateLink(ctx, clientIP(r), id, secret, login, req.Password)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, tr)
	}
}

func getStaffActivationLinks(s ActivationLinkService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		staffID, fe := parseURLUUID(r, "staff_id", "staff_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		q := r.URL.Query()

		if raw := first(q, "id"); raw != "" {
			if first(q, "limit") != "" || first(q, "offset") != "" || first(q, "status") != "" {
				writeError(w, r, invalidFields(FieldError{
					"id", "conflicting_params",
					"Параметр id не сочетается с limit, offset и status.",
				}))
				return
			}

			id, err := parseID(raw)
			if err != nil {
				writeError(w, r, invalidFields(FieldError{
					"id", "invalid_uuid",
					"id ссылки активации должен быть UUID.",
				}))
				return
			}

			ctx, cancel := callContext(r)
			defer cancel()
			link, err := s.GetStaffActivationLink(ctx, id, staffID)
			if err != nil {
				writeError(w, r, err)
				return
			}

			writeJSON(w, r, link)
			return
		}

		offset, limit, fields := parsePage(q)
		statuses, statusFields := parseActivationLinkStatuses(q)
		fields = append(fields, statusFields...)
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		links, err := s.GetStaffActivationLinks(ctx, staffID, offset, limit, statuses)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if links == nil {
			links = []domain.ActivationLink{}
		}

		writeJSON(w, r, links)
	}
}

func parseActivationLinkStatuses(
	q map[string][]string,
) ([]domain.ActivationLinkStatus, []FieldError) {
	raw := q["status"]
	if len(raw) == 0 {
		return domain.ActivationLinkAll, nil
	}

	statuses := make([]domain.ActivationLinkStatus, 0, len(raw))
	for _, s := range raw {
		switch st := domain.ActivationLinkStatus(strings.TrimSpace(s)); st {
		case domain.ActivationLinkPending,
			domain.ActivationLinkActivated,
			domain.ActivationLinkRevoked:
			statuses = append(statuses, st)
		default:
			return nil, []FieldError{*fieldInvalid("status", "invalid_value",
				"Допустимые статусы ссылки: pending, activated, revoked.")}
		}
	}

	return statuses, nil
}

func createActivationLink(s ActivationLinkService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		staffID, fe := parseURLUUID(r, "staff_id", "staff_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		created, err := s.CreateActivationLink(ctx, staffID)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, created)
	}
}

func revokeStaffActivationLinks(s ActivationLinkService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		staffID, fe := parseURLUUID(r, "staff_id", "staff_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.RevokeActivationLinks(ctx, staffID); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func revokeStaffActivationLink(s ActivationLinkService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var fields []FieldError

		staffID, fe := parseURLUUID(r, "staff_id", "staff_id должен быть UUID.")
		if fe != nil {
			fields = append(fields, *fe)
		}

		id, fe := parseURLUUID(r, "id", "id ссылки активации должен быть UUID.")
		if fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.RevokeActivationLink(ctx, id, staffID); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}
