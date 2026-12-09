package router

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

type RevocationChecker interface {
	IsRevoked(context.Context, string) (bool, error)
}

type ctxKey string

const claimsKey ctxKey = "claims"

const bearerRealm = "Bearer realm=\"bron\""

func Auth(
	secret string,
	revoker RevocationChecker,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := claimsFromRequest(r, secret, revoker)
			if claims == nil {
				writeErr(w, http.StatusUnauthorized)
				return
			}

			r = r.WithContext(
				context.WithValue(r.Context(), claimsKey, claims),
			)

			next.ServeHTTP(w, r)
		})
	}
}

func OptionalAuth(
	secret string,
	revoker RevocationChecker,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if claims := claimsFromRequest(r, secret, revoker); claims != nil {
				r = r.WithContext(
					context.WithValue(r.Context(), claimsKey, claims),
				)
			}

			next.ServeHTTP(w, r)
		})
	}
}

func RequireRole(roles ...domain.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok || claims == nil {
				writeErr(w, http.StatusUnauthorized)
				return
			}

			if !slices.Contains(roles, claims.Role) {
				writeErr(w, http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func claimsFromRequest(
	r *http.Request,
	secret string,
	revoker RevocationChecker,
) *cred.Claims {
	const prefix = "Bearer "

	tokenString, ok := strings.CutPrefix(
		strings.TrimSpace(r.Header.Get("Authorization")),
		prefix,
	)
	if !ok || tokenString == "" {
		return nil
	}

	tokenString = strings.TrimSpace(tokenString)

	claims, err := cred.VerifyToken(tokenString, secret)
	if err != nil {
		return nil
	}

	if claims.ID == "" {
		return nil
	}

	if revoker == nil {
		return claims
	}

	ctx, cancel := context.WithTimeout(r.Context(), time.Second*3)
	defer cancel()

	revoked, err := revoker.IsRevoked(ctx, claims.ID)
	if err != nil {
		slog.Error("jti revocation check failed", "err", err)
		return nil
	}

	if revoked {
		return nil
	}

	return claims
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
