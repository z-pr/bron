// Package handler
package handler

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
)

type AuthService interface {
	Login(
		context.Context,
		domain.UserLoginRequest,
	) (domain.TokenResponse, error)

	Register(
		context.Context,
		domain.UserRegisterRequest,
	) (domain.TokenResponse, error)

	RevokeSession(context.Context, string, string) error
}

type AuthHandler struct {
	s AuthService
}

func NewAuthHandler(
	s AuthService,
	r *chi.Mux,
	accessSecret string,
) AuthHandler {
	ah := AuthHandler{s}

	r.Route("/auth", func(r chi.Router) {
		r.Post("/login", ah.Login)
		r.Post("/register", ah.Register)

		r.With(router.Auth(accessSecret)).Get("/logout", ah.Logout)
	})

	return ah
}

func (h AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	refTok := strings.TrimSpace(r.Header.Get("Refresh-Token"))
	if refTok == "" {
		http.Error(w, "missing Refresh-Token", http.StatusUnauthorized)
		return
	}

	claims, ok := router.ClaimsFromContext(r.Context())
	if !ok {
		http.Error(
			w,
			"server error: no claims in context",
			http.StatusInternalServerError,
		)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), time.Second*5)
	defer cancel()
	if err := h.s.RevokeSession(ctx, claims.Subject, refTok); err != nil {
		http.Error(w, fmt.Sprintf("err: %s", err), http.StatusBadRequest)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	var req domain.UserRegisterRequest

	if err := json.UnmarshalRead(r.Body, &req); err != nil {
		http.Error(w, "cannot unmarshal json", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	ctx, cancel := context.WithTimeout(r.Context(), time.Second*5)
	defer cancel()
	tr, err := h.s.Register(ctx, req)
	if err != nil {
		http.Error(w, fmt.Sprintf("err: %s", err), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if err := json.MarshalWrite(w, tr); err != nil {
	}
}

func (h AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req domain.UserLoginRequest

	if err := json.UnmarshalRead(r.Body, &req); err != nil {
		http.Error(w, "cannot unmarshal json", http.StatusBadRequest)
		return
	}
	defer r.Body.Close()

	ctx, cancel := context.WithTimeout(r.Context(), time.Second*5)
	defer cancel()
	tr, err := h.s.Login(ctx, req)
	if err != nil {
		http.Error(w, fmt.Sprintf("err: %s", err), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	if err := json.MarshalWrite(w, tr); err != nil {
	}
}
