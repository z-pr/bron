package router

import (
	"context"
	"net/http"
	"strings"

	"github.com/z-pr/bron/internal/cred"
)

type ctxKey string

const claimsKey ctxKey = "claims"

const bearerRealm = "Bearer realm=\"bron\""

func Auth(secret string, allowed ...string) func(http.Handler) http.Handler {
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

			if len(allowed) > 0 && !contains(allowed, claims.Role) {
				writeErr(w, http.StatusForbidden)
				return
			}

			ctx := context.WithValue(r.Context(), claimsKey, claims)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func contains(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}

	return false
}

func ClaimsFromContext(ctx context.Context) (cred.Claims, bool) {
	claims, ok := ctx.Value(claimsKey).(cred.Claims)
	return claims, ok
}

func writeErr(w http.ResponseWriter, status int) {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", bearerRealm)
	}

	w.WriteHeader(status)
}
