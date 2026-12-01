package handler

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
)

type MeService interface {
	GetUserByIDPurge(context.Context, string) (domain.UserSafe, error)
	UpdateUserPurge(context.Context, string, domain.UserUpdate) error
	DeleteUserPurge(context.Context, string) error
}

type MeHandler struct {
	s MeService
}

func RegisterMeHandler(
	s MeService,
	r *chi.Mux,
	accessSecret string,
) {
	h := MeHandler{s}

	r.Route("/me", func(r chi.Router) {
		r.Use(router.Auth(accessSecret))

		r.Get("/", h.getMe)
		r.Put("/", h.updateMe)
		r.Delete("/", h.deleteMe)
	})
}

func (h MeHandler) getMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := router.ClaimsFromContext(r.Context())
	if !ok {
		http.Error(
			w,
			"cannot get claims from context",
			http.StatusInternalServerError,
		)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), time.Second*5)
	defer cancel()
	user, err := h.s.GetUserByIDPurge(ctx, claims.Subject)
	if err != nil {
		http.Error(w, fmt.Sprintf("err: %s", err), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusFound)
	if err := json.MarshalWrite(w, user); err != nil {
	}
}

func (h MeHandler) updateMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := router.ClaimsFromContext(r.Context())
	if !ok {
		http.Error(
			w,
			"cannot get claims from context",
			http.StatusInternalServerError,
		)
		return
	}

	var uu domain.UserUpdate
	if err := json.UnmarshalRead(r.Body, &uu); err != nil {
		http.Error(
			w,
			fmt.Sprintf("cannot unmarshal json: %s\n", err),
			http.StatusBadRequest,
		)
		return
	}
	defer r.Body.Close()

	ctx, cancel := context.WithTimeout(r.Context(), time.Second*5)
	defer cancel()
	if err := h.s.UpdateUserPurge(ctx, claims.Subject, uu); err != nil {
		http.Error(w, fmt.Sprintf("err: %s", err), http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h MeHandler) deleteMe(w http.ResponseWriter, r *http.Request) {
	claims, ok := router.ClaimsFromContext(r.Context())
	if !ok {
		http.Error(
			w,
			"cannot get claims from context",
			http.StatusInternalServerError,
		)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), time.Second*5)
	defer cancel()
	if err := h.s.DeleteUserPurge(ctx, claims.Subject); err != nil {
		http.Error(w, fmt.Sprintf("err: %s", err), http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusOK)
}
