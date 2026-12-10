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

type StaffActivityService interface {
	GetActivityByID(context.Context, uuid.UUID) (domain.StaffActivity, error)

	GetActivities(
		context.Context,
		uint64,
		uint64,
		domain.StaffActivityFilter,
	) ([]domain.StaffActivity, error)
}

func RegisterStaffActivityHandler(
	s StaffActivityService,
	r chi.Router,
	accessSecret string,
	revoker router.RevocationChecker,
) {
	r.Route("/activities", func(r chi.Router) {
		r.Use(router.Auth(accessSecret, revoker))
		r.Use(router.RequireRole(domain.RoleAdmin))

		r.Get("/", listStaffActivities(s))
		r.Get("/{id}", getStaffActivityByID(s))
	})
}

func listStaffActivities(s StaffActivityService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		offset, limit, fields := parsePage(q)

		rawActions := q["action"]
		actions := make([]domain.StaffActivityAction, 0, len(rawActions))
		for _, a := range rawActions {
			actions = append(actions, domain.StaffActivityAction(a))
		}

		var staffID domain.Null[uuid.UUID]
		if raw := strings.TrimSpace(first(q, "staff_id")); raw != "" {
			id, err := parseID(raw)
			if err != nil {
				fields = append(
					fields,
					*fieldInvalid("staff_id", codeInvalidUUID,
						msgStaffIDUUID),
				)
			} else {
				staffID = domain.Some(id)
			}
		}

		var entityType domain.Null[domain.StaffActivityEntityType]
		if raw := strings.TrimSpace(first(q, "entity_type")); raw != "" {
			entityType = domain.Some(domain.StaffActivityEntityType(raw))
		}

		var entityID domain.Null[uuid.UUID]
		if raw := strings.TrimSpace(first(q, "entity_id")); raw != "" {
			id, err := parseID(raw)
			if err != nil {
				fields = append(
					fields,
					*fieldInvalid("entity_id", codeInvalidUUID,
						"entity_id должен быть UUID"),
				)
			} else {
				entityID = domain.Some(id)
			}
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		activities, err := s.GetActivities(
			ctx,
			offset,
			limit,
			domain.StaffActivityFilter{
				StaffID:    staffID,
				EntityType: entityType,
				EntityID:   entityID,
				Actions:    actions,
			},
		)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if activities == nil {
			activities = []domain.StaffActivity{}
		}

		writeJSON(w, r, activities)
	}
}

func getStaffActivityByID(s StaffActivityService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id записи активности должен быть UUID")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		activity, err := s.GetActivityByID(ctx, id)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, activity)
	}
}
