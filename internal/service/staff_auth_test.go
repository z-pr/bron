package service

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/repository"
)

type fakeStaffCreds struct {
	creds domain.StaffCredentials
	err   error
}

func (f *fakeStaffCreds) GetStaffCredentials(
	context.Context,
	string,
) (domain.StaffCredentials, error) {
	return f.creds, f.err
}

type fakeStaffSessions struct {
	createCalls  int
	gotOwner     uuid.UUID
	gotTokenHash string
	gotIP        netip.Addr
	createErr    error

	refreshID   uuid.UUID
	refreshRole domain.Role
	refreshErr  error

	revokedOwner uuid.UUID
	revokedHash  string
	revokeErr    error
}

func (f *fakeStaffSessions) CreateSession(
	_ context.Context,
	owner uuid.UUID,
	tokenHash string,
	ip netip.Addr,
) error {
	f.createCalls++
	f.gotOwner = owner
	f.gotTokenHash = tokenHash
	f.gotIP = ip
	return f.createErr
}

func (f *fakeStaffSessions) RefreshSession(
	context.Context,
	string,
	string,
) (uuid.UUID, domain.Role, error) {
	return f.refreshID, f.refreshRole, f.refreshErr
}

func (f *fakeStaffSessions) RevokeSessionByTokenHash(
	_ context.Context,
	owner uuid.UUID,
	tokenHash string,
) error {
	f.revokedOwner = owner
	f.revokedHash = tokenHash
	return f.revokeErr
}

func TestStaffAuthLoginIssuesRoleTokenAndHashedSession(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	ip := netip.MustParseAddr("198.51.100.10")

	for _, role := range []domain.Role{domain.RoleAdmin, domain.RoleManager} {
		sessions := &fakeStaffSessions{}
		s := NewStaffAuthService(
			&fakeStaffCreds{creds: domain.StaffCredentials{
				ID:           id,
				PasswordHash: hashOf(t, "secretpass"),
				Role:         role,
			}},
			sessions,
			"access-secret-for-tests",
			"refresh-secret-for-tests",
			15*time.Minute,
			nil,
		)

		tr, err := s.StaffLogin(context.Background(), ip, "staff1", "secretpass")
		if err != nil {
			t.Fatalf("role %s StaffLogin: %v", role, err)
		}
		if tr.Access == "" || tr.Refresh == "" {
			t.Fatalf("empty tokens: %+v", tr)
		}
		assertRoleInAccessToken(t, tr.Access, role)
		if sessions.createCalls != 1 || sessions.gotOwner != id || sessions.gotIP != ip {
			t.Fatalf("unexpected session create: %+v", sessions)
		}
		if sessions.gotTokenHash == "" || sessions.gotTokenHash == tr.Refresh {
			t.Errorf("refresh token stored unhashed or empty: %q", sessions.gotTokenHash)
		}
	}
}

func TestStaffAuthLoginErrorsDoNotCreateSession(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	ip := netip.MustParseAddr("127.0.0.1")

	t.Run("wrong password", func(t *testing.T) {
		sessions := &fakeStaffSessions{}
		s := NewStaffAuthService(
			&fakeStaffCreds{creds: domain.StaffCredentials{
				ID:           id,
				PasswordHash: hashOf(t, "rightpass1"),
				Role:         domain.RoleManager,
			}},
			sessions,
			"access-secret-for-tests",
			"refresh-secret-for-tests",
			15*time.Minute,
			nil,
		)

		if _, err := s.StaffLogin(context.Background(), ip, "staff1", "wrongpass1"); !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("got %v, want ErrInvalidCredentials", err)
		}
		if sessions.createCalls != 0 {
			t.Error("session created on wrong password")
		}
	})

	t.Run("unknown staff", func(t *testing.T) {
		sessions := &fakeStaffSessions{}
		s := NewStaffAuthService(
			&fakeStaffCreds{err: repository.ErrStaffNotFound},
			sessions,
			"access-secret-for-tests",
			"refresh-secret-for-tests",
			15*time.Minute,
			nil,
		)

		if _, err := s.StaffLogin(context.Background(), ip, "missing", "secretpass"); !errors.Is(err, repository.ErrStaffNotFound) {
			t.Fatalf("got %v, want ErrStaffNotFound", err)
		}
		if sessions.createCalls != 0 {
			t.Error("session created for missing staff")
		}
	})
}

type fakeTokenRevoker struct {
	gotJTI string
	gotTTL time.Duration
	calls  int
}

func (f *fakeTokenRevoker) Revoke(_ context.Context, jti string, ttl time.Duration) error {
	f.calls++
	f.gotJTI = jti
	f.gotTTL = ttl
	return nil
}

func TestStaffAuthRefreshAndRevoke(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	sessions := &fakeStaffSessions{refreshID: id, refreshRole: domain.RoleAdmin}
	revoker := &fakeTokenRevoker{}
	s := NewStaffAuthService(
		&fakeStaffCreds{},
		sessions,
		"access-secret-for-tests",
		"refresh-secret-for-tests",
		15*time.Minute,
		revoker,
	)

	tr, err := s.Refresh(context.Background(), "old-refresh")
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	assertRoleInAccessToken(t, tr.Access, domain.RoleAdmin)

	sessions.refreshRole = ""
	if _, err := s.Refresh(context.Background(), "old-refresh"); !errors.Is(err, ErrPrincipalWithoutRole) {
		t.Fatalf("empty role err = %v, want ErrPrincipalWithoutRole", err)
	}

	if err := s.RevokeSession(context.Background(), id, "plain-refresh", "jti-123"); err != nil {
		t.Fatalf("RevokeSession: %v", err)
	}
	wantHash, err := cred.RefreshTokenHash("plain-refresh", "refresh-secret-for-tests")
	if err != nil {
		t.Fatal(err)
	}
	if sessions.revokedOwner != id || sessions.revokedHash != wantHash {
		t.Errorf("revoked = (%v, %q), want (%v, %q)", sessions.revokedOwner, sessions.revokedHash, id, wantHash)
	}
	if revoker.calls != 1 || revoker.gotJTI != "jti-123" || revoker.gotTTL != 15*time.Minute {
		t.Errorf("revoker = %+v", revoker)
	}
}
