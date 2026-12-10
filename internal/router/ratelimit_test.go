package router

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestRateLimitTiers(t *testing.T) {
	r := New(RateLimits{
		Health:        3,
		Docs:          2,
		Login:         2,
		Register:      2,
		AuthSensitive: 2,
		Refresh:       3,
		Write:         2,
		Default:       4,
	})

	pass := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	r.Get("/docs", pass)
	r.Get("/openapi.yaml", pass)
	r.Post("/api/v1/users/auth/login", pass)
	r.Post("/api/v1/staff/auth/login", pass)
	r.Post("/api/v1/users/auth/register", pass)
	r.Post("/api/v1/users/auth/restore", pass)
	r.Post("/api/v1/staff/activation-links/activate/{id}", pass)
	r.Put("/api/v1/users/me/password", pass)
	r.Put("/api/v1/staff/me/password", pass)
	r.Post("/api/v1/users/auth/refresh", pass)
	r.Get("/api/v1/users/auth/logout", pass)
	r.Post("/api/v1/bookings/hotels", pass)
	r.Get("/api/v1/hotels", pass)

	cases := []struct {
		name   string
		method string
		path   string
		limit  int
	}{
		{name: "healthz", method: http.MethodGet, path: "/healthz", limit: 3},
		{name: "docs", method: http.MethodGet, path: "/docs", limit: 2},
		{name: "openapi", method: http.MethodGet, path: "/openapi.yaml", limit: 2},
		{name: "user login", method: http.MethodPost, path: "/api/v1/users/auth/login", limit: 2},
		{name: "staff login", method: http.MethodPost, path: "/api/v1/staff/auth/login", limit: 2},
		{name: "register", method: http.MethodPost, path: "/api/v1/users/auth/register", limit: 2},
		{name: "restore", method: http.MethodPost, path: "/api/v1/users/auth/restore", limit: 2},
		{name: "activate link", method: http.MethodPost, path: "/api/v1/staff/activation-links/activate/123", limit: 2},
		{name: "user password", method: http.MethodPut, path: "/api/v1/users/me/password", limit: 2},
		{name: "staff password", method: http.MethodPut, path: "/api/v1/staff/me/password", limit: 2},
		{name: "refresh", method: http.MethodPost, path: "/api/v1/users/auth/refresh", limit: 3},
		{name: "logout", method: http.MethodGet, path: "/api/v1/users/auth/logout", limit: 3},
		{name: "write", method: http.MethodPost, path: "/api/v1/bookings/hotels", limit: 2},
		{name: "default", method: http.MethodGet, path: "/api/v1/hotels", limit: 4},
	}

	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			remoteAddr := fmt.Sprintf("198.51.100.%d:1234", i+1)

			for n := range tc.limit {
				req := httptest.NewRequest(tc.method, tc.path, nil)
				req.RemoteAddr = remoteAddr
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)

				if rec.Code != http.StatusOK {
					t.Fatalf("request %d: status = %d, want 200", n+1, rec.Code)
				}
				if got := rec.Header().Get("X-RateLimit-Limit"); got != strconv.Itoa(tc.limit) {
					t.Fatalf("request %d: X-RateLimit-Limit = %q, want %d", n+1, got, tc.limit)
				}
			}

			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.RemoteAddr = remoteAddr
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("request %d: status = %d, want 429", tc.limit+1, rec.Code)
			}
		})
	}
}

func TestRateLimitBucketsAreIndependent(t *testing.T) {
	r := New(RateLimits{
		Login:   1,
		Health:  2,
		Docs:    2,
		Default: 2,
	})

	pass := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	r.Post("/api/v1/users/auth/login", pass)
	r.Get("/docs", pass)
	r.Get("/api/v1/hotels", pass)

	const remoteAddr = "198.51.100.99:1234"

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/users/auth/login", nil)
	req1.RemoteAddr = remoteAddr
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first login = %d, want 200", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/users/auth/login", nil)
	req2.RemoteAddr = remoteAddr
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second login = %d, want 429", rec2.Code)
	}

	for _, path := range []string{"/healthz", "/docs", "/api/v1/hotels"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s = %d, want 200 after login bucket exhausted", path, rec.Code)
		}
	}
}

func TestRateLimitDisabled(t *testing.T) {
	r := New(RateLimits{Disabled: true})
	r.Post("/api/v1/users/auth/login", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	for i := range 20 {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/users/auth/login", nil)
		req.RemoteAddr = "198.51.100.50:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: status = %d, want 200", i+1, rec.Code)
		}
		if got := rec.Header().Get("X-RateLimit-Limit"); got != "" {
			t.Fatalf("request %d: X-RateLimit-Limit = %q, want empty", i+1, got)
		}
	}
}

func TestRateLimitTrailingSlashNormalized(t *testing.T) {
	r := New(RateLimits{Login: 1, Write: 5})
	r.Post("/api/v1/users/auth/login", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	const remoteAddr = "198.51.100.77:1234"

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/users/auth/login/", nil)
	req1.RemoteAddr = remoteAddr
	rec1 := httptest.NewRecorder()
	r.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first = %d, want 200", rec1.Code)
	}
	if got := rec1.Header().Get("X-RateLimit-Limit"); got != "1" {
		t.Fatalf("X-RateLimit-Limit = %q, want 1", got)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/users/auth/login/", nil)
	req2.RemoteAddr = remoteAddr
	rec2 := httptest.NewRecorder()
	r.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusTooManyRequests {
		t.Fatalf("second = %d, want 429", rec2.Code)
	}
}
