package service

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/repository"
)

type fakeAuth struct {
	creds     domain.UserCredentials
	credErr   error
	createID  uuid.UUID
	createErr error

	gotUser  domain.UserCreateDB
	gotLogin string
	gotToken string
	gotIP    netip.Addr

	refreshID   uuid.UUID
	refreshRole domain.Role
	refreshErr  error
	revokeErr   error

	deletedCreds domain.UserCredentials
	deletedErr   error
	restoreErr   error
	restoreID    uuid.UUID
	restoreHash  string

	oldHash, newHash string
	calls            []string
}

func (f *fakeAuth) GetCredentials(_ context.Context, unq string) (domain.UserCredentials, error) {
	f.calls = append(f.calls, "GetCredentials")
	f.gotLogin = unq
	return f.creds, f.credErr
}

func (f *fakeAuth) CreateUserWithSession(
	_ context.Context,
	u domain.UserCreateDB,
	tokenHash string,
	ip netip.Addr,
) (uuid.UUID, error) {
	f.calls = append(f.calls, "CreateUserWithSession")
	f.gotUser, f.gotToken, f.gotIP = u, tokenHash, ip
	return f.createID, f.createErr
}

func (f *fakeAuth) CreateSession(_ context.Context, _ uuid.UUID, tokenHash string, ip netip.Addr) error {
	f.calls = append(f.calls, "CreateSession")
	f.gotToken, f.gotIP = tokenHash, ip
	return nil
}

func (f *fakeAuth) RefreshSession(_ context.Context, oldHash, newHash string) (uuid.UUID, domain.Role, error) {
	f.calls = append(f.calls, "RefreshSession")
	f.oldHash, f.newHash = oldHash, newHash
	return f.refreshID, f.refreshRole, f.refreshErr
}

func (f *fakeAuth) RevokeSessionByTokenHash(context.Context, uuid.UUID, string) error {
	f.calls = append(f.calls, "RevokeSessionByTokenHash")
	return f.revokeErr
}

func (f *fakeAuth) GetDeletedCredentials(_ context.Context, unq string) (domain.UserCredentials, error) {
	f.calls = append(f.calls, "GetDeletedCredentials")
	f.gotLogin = unq
	return f.deletedCreds, f.deletedErr
}

func (f *fakeAuth) RestoreUser(_ context.Context, id uuid.UUID, passwordHash string) error {
	f.calls = append(f.calls, "RestoreUser")
	f.restoreID = id
	f.restoreHash = passwordHash
	return f.restoreErr
}

func newAuth(r AuthRepository) AuthService {
	return NewAuthService(r, "access-secret-for-tests", "refresh-secret-for-tests", 15*time.Minute, nil)
}

var testIP = netip.MustParseAddr("203.0.113.7")

func TestRegisterStoresValuesVerbatim(t *testing.T) {
	repo := &fakeAuth{createID: uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")}
	s := newAuth(repo)

	tr, err := s.Register(context.Background(), testIP, domain.UserRegisterRequest{
		Name:     "Anna Petrowna",
		Email:    "anna@example.com",
		Phone:    "9161234567",
		Password: "abcdefgh",
	})
	if err != nil {
		t.Fatal(err)
	}

	if repo.gotUser.Name != "Anna Petrowna" {
		t.Errorf("name = %q, want it unchanged", repo.gotUser.Name)
	}
	if repo.gotUser.Email != "anna@example.com" {
		t.Errorf("email = %q, want it unchanged", repo.gotUser.Email)
	}
	if repo.gotUser.Phone != "9161234567" {
		t.Errorf("phone = %q, want it unchanged", repo.gotUser.Phone)
	}
	if !strings.HasPrefix(repo.gotUser.PasswordHash, "$argon2id$") {
		t.Errorf("password was not hashed: %q", repo.gotUser.PasswordHash)
	}
	if repo.gotUser.PasswordHash == "abcdefgh" {
		t.Error("plaintext password stored")
	}
	if repo.gotIP.String() != testIP.String() {
		t.Errorf("session ip = %v, want %v", repo.gotIP, testIP)
	}

	if tr.Refresh == "" || tr.Refresh == repo.gotToken {
		t.Errorf("plaintext refresh token stored: %q vs %q", tr.Refresh, repo.gotToken)
	}
	if tr.Access == "" {
		t.Error("no access token")
	}
}

func TestRegisterPropagatesStorageError(t *testing.T) {
	boom := errors.New("duplicate key value violates unique constraint")
	s := newAuth(&fakeAuth{createErr: boom})

	_, err := s.Register(context.Background(), testIP, domain.UserRegisterRequest{
		Name: "Anna", Email: "anna@example.com", Phone: "9161234567", Password: "abcdefgh",
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want the storage error", err)
	}
}

func TestLoginLooksUpTheIdentifierAsGiven(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	repo := &fakeAuth{creds: domain.UserCredentials{ID: id, PasswordHash: hashOf(t, "rightpassword")}}
	s := newAuth(repo)

	tr, err := s.Login(context.Background(), testIP, domain.UserLoginRequest{
		Unq: "9161234567", Password: "rightpassword",
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.gotLogin != "9161234567" {
		t.Errorf("lookup key = %q, want it passed through unchanged", repo.gotLogin)
	}
	if tr.Access == "" || tr.Refresh == "" {
		t.Fatal("missing tokens")
	}
	if repo.gotToken == tr.Refresh {
		t.Error("plaintext refresh token stored")
	}
	if repo.gotIP.String() != testIP.String() {
		t.Errorf("ip = %v, want %v", repo.gotIP, testIP)
	}
}

func TestLoginWrongPassword(t *testing.T) {
	repo := &fakeAuth{creds: domain.UserCredentials{
		ID:           uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642"),
		PasswordHash: hashOf(t, "rightpassword"),
	}}
	s := newAuth(repo)

	_, err := s.Login(context.Background(), testIP, domain.UserLoginRequest{
		Unq: "anna@example.com", Password: "wrongpassword",
	})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
	if len(repo.calls) != 1 || repo.calls[0] != "GetCredentials" {
		t.Fatalf("a session was created for a failed login: %v", repo.calls)
	}
}

func TestLoginStorageErrorIsNotMasked(t *testing.T) {
	boom := errors.New("connection refused")
	s := newAuth(&fakeAuth{credErr: boom})

	_, err := s.Login(context.Background(), testIP, domain.UserLoginRequest{
		Unq: "anna@example.com", Password: "whatever12",
	})
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want the original storage error", err)
	}
}

func TestRefreshRotatesToken(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	repo := &fakeAuth{refreshID: id, refreshRole: domain.RoleUser}
	s := newAuth(repo)

	tr, err := s.Refresh(context.Background(), "old-token")
	if err != nil {
		t.Fatal(err)
	}
	if tr.Refresh == "old-token" {
		t.Error("refresh token was not rotated")
	}
	if repo.oldHash == repo.newHash {
		t.Error("stored hash did not change")
	}
	if tr.Access == "" {
		t.Fatal("no access token")
	}

	assertRoleInAccessToken(t, tr.Access, domain.RoleUser)
}

func TestRefreshKeepsStaffRole(t *testing.T) {
	for _, role := range []domain.Role{domain.RoleAdmin, domain.RoleManager} {
		t.Run(string(role), func(t *testing.T) {
			s := newAuth(&fakeAuth{
				refreshID:   uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642"),
				refreshRole: role,
			})

			tr, err := s.Refresh(context.Background(), "old-staff-token")
			if err != nil {
				t.Fatal(err)
			}

			assertRoleInAccessToken(t, tr.Access, role)
		})
	}
}

func TestRefreshRejectsPrincipalWithoutRole(t *testing.T) {
	s := newAuth(&fakeAuth{
		refreshID:   uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642"),
		refreshRole: "",
	})

	_, err := s.Refresh(context.Background(), "old-token")
	if !errors.Is(err, ErrPrincipalWithoutRole) {
		t.Fatalf("got %v, want ErrPrincipalWithoutRole", err)
	}
}

func assertRoleInAccessToken(t *testing.T, token string, want domain.Role) {
	t.Helper()

	claims, err := cred.VerifyToken(token, "access-secret-for-tests")
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if claims.Role != want {
		t.Errorf("token role = %q, want %q", claims.Role, want)
	}
}

func hashOf(t *testing.T, pass string) string {
	t.Helper()

	b, err := cred.GenerateHash(pass, &cred.DefaultParams)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestRestoreSuccessAndErrors(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")

	t.Run("happy path", func(t *testing.T) {
		r := &fakeAuth{
			deletedCreds: domain.UserCredentials{
				ID:           id,
				PasswordHash: hashOf(t, "oldpass123"),
			},
		}
		s := newAuth(r)

		if err := s.Restore(context.Background(), domain.UserRestoreRequest{
			Unq:         "restore@example.com",
			Password:    "oldpass123",
			NewPassword: "newpass456",
		}); err != nil {
			t.Fatalf("Restore: %v", err)
		}
		if r.gotLogin != "restore@example.com" || r.restoreID != id {
			t.Fatalf("unexpected args: login=%q id=%v", r.gotLogin, r.restoreID)
		}
		if r.restoreHash == "" || r.restoreHash == "newpass456" {
			t.Fatalf("invalid stored hash: %q", r.restoreHash)
		}
		ok, err := cred.CompareHashAndPassword(r.restoreHash, "newpass456")
		if err != nil || !ok {
			t.Fatalf("hash mismatch: ok=%v err=%v", ok, err)
		}
	})

	t.Run("wrong old password", func(t *testing.T) {
		r := &fakeAuth{
			deletedCreds: domain.UserCredentials{
				ID:           id,
				PasswordHash: hashOf(t, "oldpass123"),
			},
		}
		s := newAuth(r)

		err := s.Restore(context.Background(), domain.UserRestoreRequest{
			Unq:         "restore@example.com",
			Password:    "wrongpass1",
			NewPassword: "newpass456",
		})
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("got %v, want ErrInvalidCredentials", err)
		}
		if len(r.calls) != 1 || r.calls[0] != "GetDeletedCredentials" {
			t.Fatalf("calls = %v, want only GetDeletedCredentials", r.calls)
		}
	})

	t.Run("missing or active user", func(t *testing.T) {
		boom := errors.New("not found")
		r := &fakeAuth{deletedErr: boom}
		s := newAuth(r)

		err := s.Restore(context.Background(), domain.UserRestoreRequest{
			Unq:         "restore@example.com",
			Password:    "oldpass123",
			NewPassword: "newpass456",
		})
		if !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
		if len(r.calls) != 1 {
			t.Fatalf("calls = %v", r.calls)
		}
	})
}

func TestAuthMasksNotFoundAsCredentialsOrRefreshError(t *testing.T) {
	s := newAuth(&fakeAuth{
		credErr:    repository.ErrUserNotFound,
		deletedErr: repository.ErrUserNotFound,
		refreshErr: repository.ErrSessionNotFound,
	})

	if _, err := s.Login(context.Background(), testIP, domain.UserLoginRequest{
		Unq:      "missing@example.com",
		Password: "rightpassword",
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Login err = %v, want ErrInvalidCredentials", err)
	}

	if err := s.Restore(context.Background(), domain.UserRestoreRequest{
		Unq:         "missing@example.com",
		Password:    "oldpass123",
		NewPassword: "newpass456",
	}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Restore err = %v, want ErrInvalidCredentials", err)
	}

	if _, err := s.Refresh(context.Background(), "missing-token"); !errors.Is(err, ErrInvalidRefreshToken) {
		t.Fatalf("Refresh err = %v, want ErrInvalidRefreshToken", err)
	}
}
