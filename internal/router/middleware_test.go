package router

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

const testSecret = "0123456789abcdefghij-secret-key"

var testID = uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")

func ok(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }

func tokenFor(t *testing.T, role domain.Role) string {
	t.Helper()

	raw, err := cred.GenerateToken(testID, role, time.Minute, testSecret)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func withClaims(role domain.Role) context.Context {
	return context.WithValue(
		context.Background(),
		claimsKey,
		&cred.Claims{Role: role},
	)
}

func TestRequireRole(t *testing.T) {
	for _, tc := range []struct {
		name  string
		roles []domain.Role
		ctx   context.Context
		want  int
	}{
		{
			name:  "admin on an admin route",
			roles: []domain.Role{domain.RoleAdmin},
			ctx:   withClaims(domain.RoleAdmin),
			want:  http.StatusOK,
		},
		{
			name:  "manager on a staff route",
			roles: []domain.Role{domain.RoleAdmin, domain.RoleManager},
			ctx:   withClaims(domain.RoleManager),
			want:  http.StatusOK,
		},
		{
			name:  "manager kept off an admin-only route",
			roles: []domain.Role{domain.RoleAdmin},
			ctx:   withClaims(domain.RoleManager),
			want:  http.StatusForbidden,
		},
		{
			name:  "client kept off a staff route",
			roles: []domain.Role{domain.RoleAdmin, domain.RoleManager},
			ctx:   withClaims(domain.RoleUser),
			want:  http.StatusForbidden,
		},
		{

			name:  "empty role is not allowed anywhere",
			roles: []domain.Role{domain.RoleUser},
			ctx:   withClaims(""),
			want:  http.StatusForbidden,
		},
		{

			name:  "mounted without Auth",
			roles: []domain.Role{domain.RoleAdmin},
			ctx:   context.Background(),
			want:  http.StatusUnauthorized,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := RequireRole(tc.roles...)(http.HandlerFunc(ok))

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/x", nil).
				WithContext(tc.ctx))

			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestForbiddenCarriesNoAuthChallenge(t *testing.T) {
	rec := httptest.NewRecorder()
	RequireRole(domain.RoleAdmin)(http.HandlerFunc(ok)).
		ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil).
			WithContext(withClaims(domain.RoleManager)))

	if got := rec.Header().Get("WWW-Authenticate"); got != "" {
		t.Errorf("403 should not ask for credentials, got %q", got)
	}
}

func TestAuthThenRequireRole(t *testing.T) {
	for _, tc := range []struct {
		name   string
		bearer string
		want   int
	}{
		{name: "admin token", bearer: "Bearer " + tokenFor(t, domain.RoleAdmin), want: http.StatusOK},
		{name: "client token", bearer: "Bearer " + tokenFor(t, domain.RoleUser), want: http.StatusForbidden},
		{name: "no header", want: http.StatusUnauthorized},
		{name: "wrong scheme", bearer: "Basic dXNlcjpwYXNz", want: http.StatusUnauthorized},
		{name: "empty bearer", bearer: "Bearer ", want: http.StatusUnauthorized},
		{name: "garbage token", bearer: "Bearer not.a.jwt", want: http.StatusUnauthorized},
		{name: "expired token", bearer: "Bearer " + expiredToken(t), want: http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := Auth(testSecret, nil)(RequireRole(domain.RoleAdmin)(http.HandlerFunc(ok)))

			req := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
			if tc.bearer != "" {
				req.Header.Set("Authorization", tc.bearer)
			}

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestClaimsFromContextExposesSubjectAndRole(t *testing.T) {
	token := tokenFor(t, domain.RoleAdmin)

	claims, err := cred.VerifyToken(token, testSecret)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.WithValue(context.Background(), claimsKey, claims)

	got, ok := ClaimsFromContext(ctx)
	if !ok {
		t.Fatal("claims missing")
	}
	if got.Subject != testID.String() || got.Role != domain.RoleAdmin {
		t.Errorf("got %+v", got)
	}

	if _, ok := ClaimsFromContext(context.Background()); ok {
		t.Error("claims reported present on an empty context")
	}
}

func expiredToken(t *testing.T) string {
	t.Helper()

	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, cred.Claims{
		Role: domain.RoleAdmin,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   testID.String(),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute)),
		},
	}).SignedString([]byte(testSecret))
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

type stubRevocationChecker struct {
	revoked bool
	err     error
}

func (s stubRevocationChecker) IsRevoked(context.Context, string) (bool, error) {
	return s.revoked, s.err
}

func TestAuthRejectsRevokedJTI(t *testing.T) {
	tok := tokenFor(t, domain.RoleUser)

	for _, tc := range []struct {
		name    string
		checker RevocationChecker
		want    int
	}{
		{name: "active", checker: stubRevocationChecker{revoked: false}, want: http.StatusOK},
		{name: "revoked", checker: stubRevocationChecker{revoked: true}, want: http.StatusUnauthorized},
		{name: "checker error fails closed", checker: stubRevocationChecker{err: errors.New("redis down")}, want: http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := Auth(testSecret, tc.checker)(http.HandlerFunc(ok))
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer "+tok)

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

func TestOptionalAuthIgnoresRevokedJTI(t *testing.T) {
	tok := tokenFor(t, domain.RoleUser)

	var hasClaims bool
	h := OptionalAuth(testSecret, stubRevocationChecker{revoked: true})(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, hasClaims = ClaimsFromContext(r.Context())
			w.WriteHeader(http.StatusOK)
		}),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if hasClaims {
		t.Fatal("revoked token should not attach claims in OptionalAuth")
	}
}
