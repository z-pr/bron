package router

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/httprate"
)

type RateLimits struct {
	Disabled      bool
	Default       int
	Health        int
	Docs          int
	Login         int
	Register      int
	AuthSensitive int
	Refresh       int
	Write         int
}

func DefaultRateLimits() RateLimits {
	return RateLimits{
		Default:       60,
		Health:        100,
		Docs:          20,
		Login:         10,
		Register:      10,
		AuthSensitive: 10,
		Refresh:       30,
		Write:         30,
	}
}

func (rl RateLimits) withDefaults() RateLimits {
	d := DefaultRateLimits()
	if rl.Default <= 0 {
		rl.Default = d.Default
	}

	if rl.Health <= 0 {
		rl.Health = d.Health
	}

	if rl.Docs <= 0 {
		rl.Docs = d.Docs
	}

	if rl.Login <= 0 {
		rl.Login = d.Login
	}

	if rl.Register <= 0 {
		rl.Register = d.Register
	}

	if rl.AuthSensitive <= 0 {
		rl.AuthSensitive = d.AuthSensitive
	}

	if rl.Refresh <= 0 {
		rl.Refresh = d.Refresh
	}

	if rl.Write <= 0 {
		rl.Write = d.Write
	}

	return rl
}

func limitByIP(rpm int) func(http.Handler) http.Handler {
	return httprate.LimitBy(
		rpm,
		time.Minute,
		func(r *http.Request) (string, error) {
			return httprate.CanonicalizeIP(
				middleware.GetClientIP(r.Context()),
			), nil
		},
	)
}

func rateLimiter(limits RateLimits) func(http.Handler) http.Handler {
	if limits.Disabled {
		return func(next http.Handler) http.Handler {
			return next
		}
	}

	limits = limits.withDefaults()

	healthLim := limitByIP(limits.Health)
	docsLim := limitByIP(limits.Docs)
	loginLim := limitByIP(limits.Login)
	registerLim := limitByIP(limits.Register)
	authSensitiveLim := limitByIP(limits.AuthSensitive)
	refreshLim := limitByIP(limits.Refresh)
	writeLim := limitByIP(limits.Write)
	defaultLim := limitByIP(limits.Default)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			path := trimTrailingSlash(req.URL.Path)

			var selected func(http.Handler) http.Handler
			switch {
			case path == HealthPath:
				selected = healthLim
			case path == "/docs" || path == "/openapi.yaml":
				selected = docsLim
			case req.Method == http.MethodPost &&
				(path == "/api/v1/users/auth/login" || path == "/api/v1/staff/auth/login"):
				selected = loginLim
			case req.Method == http.MethodPost &&
				path == "/api/v1/users/auth/register":
				selected = registerLim
			case (req.Method == http.MethodPost &&
				(path == "/api/v1/users/auth/restore" ||
					strings.HasPrefix(path, "/api/v1/staff/activation-links/activate/"))) ||
				(req.Method == http.MethodPut &&
					(path == "/api/v1/users/me/password" || path == "/api/v1/staff/me/password")):
				selected = authSensitiveLim
			case (req.Method == http.MethodPost &&
				(path == "/api/v1/users/auth/refresh" || path == "/api/v1/staff/auth/refresh")) ||
				(req.Method == http.MethodGet &&
					(path == "/api/v1/users/auth/logout" || path == "/api/v1/staff/auth/logout")):
				selected = refreshLim
			case req.Method == http.MethodPost ||
				req.Method == http.MethodPut ||
				req.Method == http.MethodPatch ||
				req.Method == http.MethodDelete:
				selected = writeLim
			default:
				selected = defaultLim
			}

			selected(next).ServeHTTP(w, req)
		})
	}
}

func trimTrailingSlash(p string) string {
	if len(p) > 1 {
		return strings.TrimRight(p, "/")
	}

	return p
}
