// Package router
package router

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/go-chi/httprate"
)

// HealthPath is the liveness probe. It answers without touching the database,
// so it stays useful while the pool is degraded.
const HealthPath = "/healthz"

// DefaultRateLimit is the per-IP request budget applied when the config does
// not set one.
const DefaultRateLimit = 60

var trustedProxyCIDRs = []string{
	"127.0.0.1/32",
	"::1/128",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"100.64.0.0/10",
}

func New(rateLimitPerMinute int) *chi.Mux {
	if rateLimitPerMinute <= 0 {
		rateLimitPerMinute = DefaultRateLimit
	}

	r := chi.NewRouter()

	r.Use(middleware.CleanPath)
	r.Use(middleware.Recoverer)
	r.Use(middleware.RequestID)

	r.Use(middleware.ClientIPFromRemoteAddr)
	r.Use(middleware.ClientIPFromXFF(trustedProxyCIDRs...))

	r.Use(cors.Handler(cors.Options{
		AllowedOrigins: []string{"http://*", "https://*"},
		AllowedMethods: []string{
			"GET",
			"POST",
			"PUT",
			"PATCH",
			"DELETE",
			"HEAD",
			"OPTIONS",
		},
		AllowedHeaders: []string{
			"Accept",
			"Authorization",
			"Content-Type",
			"X-CSRF-Token",
			"X-Requested-With",
		},
		ExposedHeaders: []string{
			"X-RateLimit-Limit",
			"X-RateLimit-Remaining",
			"X-RateLimit-Reset",
			"Retry-After",
		},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// chi requires every middleware to be registered before any route, so the
	// probe cannot simply be mounted ahead of the limiter. It is exempted here
	// instead: an orchestrator may poll it far more often than the API budget
	// allows, and a health check that can answer 429 is worse than none.
	limited := httprate.LimitBy(
		rateLimitPerMinute,
		time.Minute,
		func(r *http.Request) (string, error) {
			return httprate.CanonicalizeIP(middleware.GetClientIP(r.Context())), nil
		},
	)

	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.URL.Path == HealthPath {
				next.ServeHTTP(w, req)
				return
			}
			limited(next).ServeHTTP(w, req)
		})
	})

	r.Get(HealthPath, healthz)

	return r
}

func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"status":"ok"}`))
}
