package handler

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/service"
)

type stubAuthService struct{}

func (stubAuthService) Login(
	context.Context,
	netip.Addr,
	domain.UserLoginRequest,
) (domain.TokenResponse, error) {
	return domain.TokenResponse{}, nil
}

func (stubAuthService) Register(
	context.Context,
	netip.Addr,
	domain.UserRegisterRequest,
) (domain.TokenResponse, error) {
	return domain.TokenResponse{}, nil
}

func (stubAuthService) Refresh(
	context.Context,
	string,
) (domain.TokenResponse, error) {
	return domain.TokenResponse{}, nil
}

func (stubAuthService) RevokeSession(
	context.Context,
	uuid.UUID,
	string,
	string,
) error {
	return nil
}

func (stubAuthService) Restore(
	context.Context,
	domain.UserRestoreRequest,
) error {
	return nil
}

type stubMeService struct{}

func (stubMeService) GetUserByIDPurge(
	context.Context,
	uuid.UUID,
) (domain.UserSafe, error) {
	return domain.UserSafe{}, nil
}

func (stubMeService) UpdatePassword(
	context.Context,
	uuid.UUID,
	string,
) error {
	return nil
}

func (stubMeService) UpdateUserPurge(
	context.Context,
	uuid.UUID,
	domain.UserUpdate,
) error {
	return nil
}

func (stubMeService) DeleteUserPurge(context.Context, uuid.UUID) error {
	return nil
}

func (stubMeService) GetSession(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) (domain.SessionList, error) {
	return domain.SessionList{}, nil
}

func (stubMeService) GetUserSessionsPurge(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
) ([]domain.SessionList, error) {
	return nil, nil
}

func (stubMeService) GetUserAccount(
	context.Context,
	uuid.UUID,
) (domain.AccountSafe, error) {
	return domain.AccountSafe{}, nil
}

func (stubMeService) TopUpAccountBalanceByUserID(
	context.Context,
	uuid.UUID,
	float64,
) error {
	return nil
}

func (stubMeService) GetUserTopUp(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) (domain.TopUp, error) {
	return domain.TopUp{}, nil
}

func (stubMeService) GetTopUpsByUserID(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
) ([]domain.TopUp, error) {
	return nil, nil
}

type stubStaffAuthService struct{}

func (stubStaffAuthService) StaffLogin(
	context.Context,
	netip.Addr,
	string,
	string,
) (domain.TokenResponse, error) {
	return domain.TokenResponse{}, nil
}

func (stubStaffAuthService) Refresh(
	context.Context,
	string,
) (domain.TokenResponse, error) {
	return domain.TokenResponse{}, nil
}

func (stubStaffAuthService) RevokeSession(
	context.Context,
	uuid.UUID,
	string,
	string,
) error {
	return nil
}

func TestUserAndStaffRoleGuards(t *testing.T) {
	const secret = "test-access-secret-0123456789abcdef"

	r := chi.NewRouter()
	MountUsers(r, stubAuthService{}, stubMeService{}, nil, secret, nil)
	r.Route("/staff", func(r chi.Router) {
		RegisterStaffHandler(stubStaffAuthService{}, nil, nil, r, secret, nil)
	})

	id := uuid.New()
	userTok, err := cred.GenerateToken(id, domain.RoleUser, time.Minute, secret)
	if err != nil {
		t.Fatal(err)
	}
	adminTok, err := cred.GenerateToken(id, domain.RoleAdmin, time.Minute, secret)
	if err != nil {
		t.Fatal(err)
	}
	managerTok, err := cred.GenerateToken(id, domain.RoleManager, time.Minute, secret)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		path   string
		token  string
		header string
		want   int
	}{
		{name: "user gets me", path: "/users/me/", token: userTok, want: http.StatusOK},
		{name: "admin blocked on users me", path: "/users/me/", token: adminTok, want: http.StatusForbidden},
		{name: "manager blocked on users me", path: "/users/me/", token: managerTok, want: http.StatusForbidden},
		{name: "user logs out", path: "/users/auth/logout", token: userTok, header: "tok", want: http.StatusNoContent},
		{name: "admin blocked on users logout", path: "/users/auth/logout", token: adminTok, header: "tok", want: http.StatusForbidden},
		{name: "manager blocked on users logout", path: "/users/auth/logout", token: managerTok, header: "tok", want: http.StatusForbidden},
		{name: "user blocked on staff logout", path: "/staff/auth/logout", token: userTok, header: "tok", want: http.StatusForbidden},
		{name: "admin logs out of staff", path: "/staff/auth/logout", token: adminTok, header: "tok", want: http.StatusNoContent},
		{name: "manager logs out of staff", path: "/staff/auth/logout", token: managerTok, header: "tok", want: http.StatusNoContent},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			if tc.header != "" {
				req.Header.Set("Refresh-Token", tc.header)
			}

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

type stubTopUpRepo struct {
	service.UserRepository
}

func (stubTopUpRepo) TopUpAccountBalanceByUserID(
	context.Context,
	uuid.UUID,
	float64,
) error {
	return nil
}

func TestTopUpMeValidationAndRoleGuard(t *testing.T) {
	const secret = "test-access-secret-0123456789abcdef"

	r := chi.NewRouter()
	us := service.NewUserService(stubTopUpRepo{})
	MountUsers(r, stubAuthService{}, &us, nil, secret, nil)

	id := uuid.New()
	userTok, err := cred.GenerateToken(id, domain.RoleUser, time.Minute, secret)
	if err != nil {
		t.Fatal(err)
	}
	managerTok, err := cred.GenerateToken(id, domain.RoleManager, time.Minute, secret)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		token    string
		body     string
		want     int
		wantCode string
	}{
		{name: "valid max", token: userTok, body: `{"amount": 500}`, want: http.StatusNoContent},
		{name: "zero amount", token: userTok, body: `{"amount": 0}`, want: http.StatusBadRequest, wantCode: codeTooSmall},
		{name: "negative amount", token: userTok, body: `{"amount": -10}`, want: http.StatusBadRequest, wantCode: codeTooSmall},
		{name: "over max", token: userTok, body: `{"amount": 500.01}`, want: http.StatusBadRequest, wantCode: "too_large"},
		{name: "manager forbidden", token: managerTok, body: `{"amount": 100}`, want: http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPost,
				"/users/me/top-ups/",
				strings.NewReader(tc.body),
			)
			req.Header.Set("Authorization", "Bearer "+tc.token)

			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body.String())
			}

			if tc.wantCode == "" {
				return
			}

			var resp struct {
				Error struct {
					Fields []FieldError `json:"fields"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			if len(resp.Error.Fields) != 1 || resp.Error.Fields[0].Code != tc.wantCode {
				t.Fatalf("fields = %+v, want code %q", resp.Error.Fields, tc.wantCode)
			}
		})
	}
}
