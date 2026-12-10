package handler

import (
	"context"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
	"github.com/z-pr/bron/pkg/validate"
)

const requestTimeout = 3 * time.Second

type AuthService interface {
	Login(
		context.Context,
		netip.Addr,
		domain.UserLoginRequest,
	) (domain.TokenResponse, error)

	Register(
		context.Context,
		netip.Addr,
		domain.UserRegisterRequest,
	) (domain.TokenResponse, error)

	Refresh(context.Context, string) (domain.TokenResponse, error)

	RevokeSession(context.Context, uuid.UUID, string, string) error
	Restore(context.Context, domain.UserRestoreRequest) error
}

func MountUsers(
	r chi.Router,
	auth AuthService,
	me MeService,
	refunds RefundService,
	accessSecret string,
	revoker router.RevocationChecker,
) {
	r.Route("/users", func(r chi.Router) {
		RegisterAuthHandler(auth, r, accessSecret, revoker)
		RegisterMeHandler(me, r, accessSecret, revoker)
		RegisterUserRefundHandler(refunds, r, accessSecret, revoker)
	})
}

func RegisterAuthHandler(
	s AuthService,
	r chi.Router,
	accessSecret string,
	revoker router.RevocationChecker,
) {
	r.Route("/auth", func(r chi.Router) {
		r.Post("/login", login(s))
		r.Post("/register", register(s))

		r.Post("/refresh", refresh(s))
		r.Post("/restore", restore(s))

		r.With(
			router.Auth(accessSecret, revoker),
			router.RequireRole(domain.RoleUser),
		).Get("/logout", logout(s))
	})
}

func callContext(r *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), requestTimeout)
}

func clientIP(r *http.Request) netip.Addr {
	ip := middleware.GetClientIPAddr(r.Context())
	if !ip.IsValid() {
		return netip.IPv4Unspecified()
	}

	return ip.WithZone("").Unmap()
}

func logout(s AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		refTok := strings.TrimSpace(r.Header.Get("Refresh-Token"))
		if refTok == "" {
			writeError(w, r, validate.Fields(validate.FieldError{
				Field: "Refresh-Token",
				Code:  validate.CodeRequired,
			}))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.RevokeSession(
			ctx,
			uID,
			refTok,
			jtiOf(r),
		); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func register(s AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserRegisterRequest
		if !decodeAndValidate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		tr, err := s.Register(ctx, clientIP(r), req)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, tr)
	}
}

func refresh(s AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserRefreshRequest
		if !decodeAndValidate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		tr, err := s.Refresh(ctx, req.Refresh)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, tr)
	}
}

func login(s AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserLoginRequest
		if !decodeAndValidate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		tr, err := s.Login(ctx, clientIP(r), req)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, tr)
	}
}

func restore(s AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserRestoreRequest
		if !decodeAndValidate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.Restore(ctx, req); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}
