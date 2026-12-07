package router

import (
	"context"
	"net/http"
	"strings"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

type ctxKey string

const claimsKey ctxKey = "claims"

const bearerRealm = "Bearer realm=\"bron\""

func Auth(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimSpace(r.Header.Get("Authorization"))

			const prefix = "Bearer "
			if !strings.HasPrefix(raw, prefix) {
				writeErr(w, http.StatusUnauthorized)
				return
			}

			tokenString := raw[len(prefix):]
			if tokenString == "" {
				writeErr(w, http.StatusUnauthorized)
				return
			}

			claims, err := cred.VerifyToken(tokenString, secret)
			if err != nil {
				writeErr(w, http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), claimsKey, claims)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func OptionalAuth(secret string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw := strings.TrimSpace(r.Header.Get("Authorization"))

			const prefix = "Bearer "
			if strings.HasPrefix(raw, prefix) {
				tokenString := raw[len(prefix):]
				if tokenString != "" {
					if claims, err := cred.VerifyToken(tokenString, secret); err == nil {
						ctx := context.WithValue(r.Context(), claimsKey, claims)
						r = r.WithContext(ctx)
					}
				}
			}

			next.ServeHTTP(w, r)
		})
	}
}

func RequireRole(roles ...domain.Role) func(http.Handler) http.Handler {
	allowed := make(map[domain.Role]struct{}, len(roles))
	for _, role := range roles {
		allowed[role] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				writeErr(w, http.StatusUnauthorized)
				return
			}

			if _, ok := allowed[claims.Role]; !ok {
				writeErr(w, http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func ClaimsFromContext(ctx context.Context) (*cred.Claims, bool) {
	claims, ok := ctx.Value(claimsKey).(*cred.Claims)
	return claims, ok
}

func writeErr(w http.ResponseWriter, status int) {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", bearerRealm)
	}

	w.WriteHeader(status)
}
