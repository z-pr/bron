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
)

type fakeActivationLinkRepo struct {
	createID      uuid.UUID
	createErr     error
	gotStaffID    uuid.UUID
	gotSecretHash string
	gotTTL        time.Duration

	gotLinkID     uuid.UUID
	gotActSecHash string
	gotLogin      string
	gotPassHash   string
	activateStaff uuid.UUID
	activateRole  domain.Role
	activateErr   error
	links         []domain.ActivationLink
	linksErr      error
	link          domain.ActivationLink
	linkErr       error
	revokeOneErr  error
	revokeManyErr error
}

func (f *fakeActivationLinkRepo) CreateActivationLink(
	_ context.Context,
	staffID uuid.UUID,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	f.gotStaffID = staffID
	f.gotSecretHash = secretHash
	f.gotTTL = ttl
	return f.createID, f.createErr
}

func (f *fakeActivationLinkRepo) ActivateLink(
	_ context.Context,
	id uuid.UUID,
	secretHash, login, passwordHash string,
) (uuid.UUID, domain.Role, error) {
	f.gotLinkID = id
	f.gotActSecHash = secretHash
	f.gotLogin = login
	f.gotPassHash = passwordHash
	return f.activateStaff, f.activateRole, f.activateErr
}

func (f *fakeActivationLinkRepo) GetStaffActivationLinks(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
	[]domain.ActivationLinkStatus,
) ([]domain.ActivationLink, error) {
	return f.links, f.linksErr
}

func (f *fakeActivationLinkRepo) GetStaffActivationLink(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) (domain.ActivationLink, error) {
	return f.link, f.linkErr
}

func (f *fakeActivationLinkRepo) RevokeActivationLink(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) error {
	return f.revokeOneErr
}

func (f *fakeActivationLinkRepo) RevokeActivationLinks(
	context.Context,
	uuid.UUID,
) error {
	return f.revokeManyErr
}

func TestActivationLinkServiceCreateAndActivate(t *testing.T) {
	staffID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	linkID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b643")
	ip := netip.MustParseAddr("198.51.100.12")
	ttl := 12 * time.Hour

	repo := &fakeActivationLinkRepo{
		createID:      linkID,
		activateStaff: staffID,
		activateRole:  domain.RoleManager,
	}
	sessions := &fakeStaffSessions{}
	s := NewActivationLinkService(
		repo,
		sessions,
		ttl,
		testLinkSecret,
		"access-secret-for-tests",
		"refresh-secret-for-tests",
		15*time.Minute,
	)

	created, err := s.CreateActivationLink(context.Background(), staffID)
	if err != nil {
		t.Fatalf("CreateActivationLink: %v", err)
	}
	if created.LinkID != linkID || repo.gotStaffID != staffID || repo.gotTTL != ttl {
		t.Fatalf("unexpected create state: created=%+v repo=%+v", created, repo)
	}
	if len(created.Secret) != 20 {
		t.Errorf("secret len = %d, want 20", len(created.Secret))
	}
	wantHash, err := cred.RefreshTokenHash(created.Secret, testLinkSecret)
	if err != nil {
		t.Fatal(err)
	}
	if repo.gotSecretHash != wantHash {
		t.Errorf("stored secret hash = %q, want %q", repo.gotSecretHash, wantHash)
	}

	tr, err := s.ActivateLink(
		context.Background(),
		ip,
		linkID,
		created.Secret,
		"mgr1",
		"strongpass1",
	)
	if err != nil {
		t.Fatalf("ActivateLink: %v", err)
	}
	if repo.gotLinkID != linkID || repo.gotActSecHash != wantHash || repo.gotLogin != "mgr1" {
		t.Fatalf("unexpected activate args: %+v", repo)
	}
	if repo.gotPassHash == "" || repo.gotPassHash == "strongpass1" {
		t.Fatalf("unexpected password hash: %q", repo.gotPassHash)
	}
	ok, err := cred.CompareHashAndPassword(repo.gotPassHash, "strongpass1")
	if err != nil || !ok {
		t.Fatalf("hash mismatch: ok=%v err=%v", ok, err)
	}
	assertRoleInAccessToken(t, tr.Access, domain.RoleManager)
	if sessions.createCalls != 1 || sessions.gotOwner != staffID || sessions.gotIP != ip {
		t.Fatalf("unexpected session create: %+v", sessions)
	}
	if sessions.gotTokenHash == "" || sessions.gotTokenHash == tr.Refresh {
		t.Errorf("refresh token stored unhashed or empty: %q", sessions.gotTokenHash)
	}
}

func TestActivationLinkServiceDelegationAndErrors(t *testing.T) {
	staffID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	linkID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b643")
	ip := netip.MustParseAddr("127.0.0.1")
	boom := errors.New("db down")

	repo := &fakeActivationLinkRepo{
		links:         []domain.ActivationLink{{ID: linkID, StaffID: staffID}},
		link:          domain.ActivationLink{ID: linkID, StaffID: staffID},
		activateErr:   boom,
		revokeOneErr:  boom,
		revokeManyErr: boom,
	}
	sessions := &fakeStaffSessions{}
	s := NewActivationLinkService(
		repo,
		sessions,
		time.Hour,
		testLinkSecret,
		"access-secret-for-tests",
		"refresh-secret-for-tests",
		15*time.Minute,
	)

	if _, err := s.ActivateLink(context.Background(), ip, linkID, "secret", "mgr1", "strongpass1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
	}
	if sessions.createCalls != 0 {
		t.Error("session created on ActivateLink error")
	}
	if got, err := s.GetStaffActivationLinks(context.Background(), staffID, 0, 10, domain.ActivationLinkAll); err != nil || len(got) != 1 {
		t.Fatalf("GetStaffActivationLinks = %+v, %v", got, err)
	}
	if got, err := s.GetStaffActivationLink(context.Background(), linkID, staffID); err != nil || got.ID != linkID {
		t.Fatalf("GetStaffActivationLink = %+v, %v", got, err)
	}
	if err := s.RevokeActivationLink(context.Background(), linkID, staffID); !errors.Is(err, boom) {
		t.Fatalf("RevokeActivationLink = %v, want boom", err)
	}
	if err := s.RevokeActivationLinks(context.Background(), staffID); !errors.Is(err, boom) {
		t.Fatalf("RevokeActivationLinks = %v, want boom", err)
	}
}
