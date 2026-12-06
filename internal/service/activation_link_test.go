package service

import (
	"context"
	"errors"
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
	gotTTL        time.Duration
	gotLogin      string
	gotPassHash   string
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
	ttl time.Duration,
) (uuid.UUID, error) {
	f.gotStaffID = staffID
	f.gotTTL = ttl
	return f.createID, f.createErr
}

func (f *fakeActivationLinkRepo) ActivateLink(
	_ context.Context,
	login, passwordHash string,
) error {
	f.gotLogin = login
	f.gotPassHash = passwordHash
	return f.activateErr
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
	ttl := 12 * time.Hour

	repo := &fakeActivationLinkRepo{createID: linkID}
	s := NewActivationLinkService(repo, ttl)

	gotID, err := s.CreateActivationLink(context.Background(), staffID)
	if err != nil {
		t.Fatalf("CreateActivationLink: %v", err)
	}
	if gotID != linkID || repo.gotStaffID != staffID || repo.gotTTL != ttl {
		t.Fatalf("unexpected create state: id=%v repo=%+v", gotID, repo)
	}

	if err := s.ActivateLink(context.Background(), "mgr1", "strongpass1"); err != nil {
		t.Fatalf("ActivateLink: %v", err)
	}
	if repo.gotLogin != "mgr1" || repo.gotPassHash == "" || repo.gotPassHash == "strongpass1" {
		t.Fatalf("unexpected activate args: login=%q hash=%q", repo.gotLogin, repo.gotPassHash)
	}
	ok, err := cred.CompareHashAndPassword(repo.gotPassHash, "strongpass1")
	if err != nil || !ok {
		t.Fatalf("hash mismatch: ok=%v err=%v", ok, err)
	}
}

func TestActivationLinkServiceDelegationAndErrors(t *testing.T) {
	staffID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	linkID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b643")
	boom := errors.New("db down")

	repo := &fakeActivationLinkRepo{
		links:         []domain.ActivationLink{{ID: linkID, StaffID: staffID}},
		link:          domain.ActivationLink{ID: linkID, StaffID: staffID},
		activateErr:   boom,
		revokeOneErr:  boom,
		revokeManyErr: boom,
	}
	s := NewActivationLinkService(repo, time.Hour)

	if err := s.ActivateLink(context.Background(), "mgr1", "strongpass1"); !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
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
