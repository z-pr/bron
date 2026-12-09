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
		refTok := strings.TrimSpace(r.Header.Get("Refresh-Token"))
		if refTok == "" {
			writeError(w, r, invalidFields(*fieldRequired("Refresh-Token",
				msgRefreshTokenHeaderReq)))
			return
		}

		uID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.RevokeSession(ctx, uID, refTok, jtiOf(r)); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func register(s AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserRegisterRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var fields []FieldError

		if name, fe := validName(req.Name); fe != nil {
			fields = append(fields, *fe)
		} else {
			req.Name = name
		}

		if email, fe := validEmail("email", req.Email); fe != nil {
			fields = append(fields, *fe)
		} else {
			req.Email = email
		}

		if phone, fe := validPhone("phone_number", req.Phone); fe != nil {
			fields = append(fields, *fe)
		} else {
			req.Phone = phone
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
		if !decodeBody(w, r, &req) {
			return
		}

		token := strings.TrimSpace(req.Refresh)
		if token == "" {
			writeError(w, r, invalidFields(*fieldRequired("refresh_token",
				msgRefreshTokenRequired)))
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

func login(s AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserLoginRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var fields []FieldError

		unq := strings.TrimSpace(req.Unq)
		switch {
		case unq == "":
			fields = append(fields, *fieldRequired("unq", msgUnqRequired))
		case strings.Contains(unq, "@"):
			if normalized, fe := validEmail("unq", unq); fe != nil {
				fields = append(fields, *fe)
			} else {
				unq = normalized
			}
		default:
			if normalized, fe := validPhone("unq", unq); fe != nil {
				fields = append(fields, *fe)
			} else {
				unq = normalized
			}
		}

		if fe := validPassword("password", req.Password); fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		req.Unq = unq

		ctx, cancel := callContext(r)
		defer cancel()
		tr, err := s.Login(ctx, clientIP(r), req)
		if err != nil {
			writeError(w, r, maskLoginFailure(err))
			return
		}

		writeJSON(w, r, tr)
	}
}

func restore(s AuthService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req domain.UserRestoreRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var fields []FieldError

		unq := strings.TrimSpace(req.Unq)
		switch {
		case unq == "":
			fields = append(fields, *fieldRequired("unq", msgUnqRequired))
		case strings.Contains(unq, "@"):
			if normalized, fe := validEmail("unq", unq); fe != nil {
				fields = append(fields, *fe)
			} else {
				unq = normalized
			}
		default:
			if normalized, fe := validPhone("unq", unq); fe != nil {
				fields = append(fields, *fe)
			} else {
				unq = normalized
			}
		}

		if fe := validPassword("password", req.Password); fe != nil {
			fields = append(fields, *fe)
		}

		if fe := validPassword("new_password", req.NewPassword); fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		req.Unq = unq

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.Restore(ctx, req); err != nil {
			writeError(w, r, maskLoginFailure(err))
			return
		}

		writeNoContent(w, r)
	}
}
