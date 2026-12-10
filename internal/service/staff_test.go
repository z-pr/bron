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

const testLinkSecret = "test-link-secret-0123456789abcdef"

type fakeStaffRepo struct {
	createID      uuid.UUID
	createErr     error
	gotCreate     domain.StaffCreate
	gotSecretHash string
	gotTTL        time.Duration
	updateErr     error
	gotPassHash   string
	staff         domain.StaffSafe
	getErr        error
	list          []domain.StaffSafe
	listErr       error
	blockErr      error
	unblockErr    error
	creds         domain.StaffCredentials
	credsErr      error
	calls         []string
}

func (f *fakeStaffRepo) CreateStaffWithActivationLink(
	_ context.Context,
	c domain.StaffCreate,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	f.calls = append(f.calls, "CreateStaffWithActivationLink")
	f.gotCreate = c
	f.gotSecretHash = secretHash
	f.gotTTL = ttl
	return f.createID, f.createErr
}

func (f *fakeStaffRepo) GetStaffMe(
	context.Context,
	uuid.UUID,
) (domain.StaffSafe, error) {
	f.calls = append(f.calls, "GetStaffMe")
	return f.staff, f.getErr
}

func (f *fakeStaffRepo) GetStaffByID(
	context.Context,
	uuid.UUID,
) (domain.StaffSafe, error) {
	f.calls = append(f.calls, "GetStaffByID")
	return f.staff, f.getErr
}

func (f *fakeStaffRepo) GetStaffByLogin(
	context.Context,
	string,
) (domain.StaffSafe, error) {
	f.calls = append(f.calls, "GetStaffByLogin")
	return f.staff, f.getErr
}

func (f *fakeStaffRepo) GetStaff(
	context.Context,
	uint64,
	uint64,
	[]domain.StaffKind,
) ([]domain.StaffSafe, error) {
	f.calls = append(f.calls, "GetStaff")
	return f.list, f.listErr
}

func (f *fakeStaffRepo) UpdateStaffPassword(
	_ context.Context,
	_ uuid.UUID,
	hash string,
) error {
	f.calls = append(f.calls, "UpdateStaffPassword")
	f.gotPassHash = hash
	return f.updateErr
}

func (f *fakeStaffRepo) BlockStaff(context.Context, uuid.UUID) error {
	f.calls = append(f.calls, "BlockStaff")
	return f.blockErr
}

func (f *fakeStaffRepo) UnblockStaff(context.Context, uuid.UUID) error {
	f.calls = append(f.calls, "UnblockStaff")
	return f.unblockErr
}

func (f *fakeStaffRepo) GetStaffCredentials(
	context.Context,
	string,
) (domain.StaffCredentials, error) {
	f.calls = append(f.calls, "GetStaffCredentials")
	return f.creds, f.credsErr
}

func TestStaffServiceCreateStaff(t *testing.T) {
	linkID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b643")
	ttl := 24 * time.Hour

	repo := &fakeStaffRepo{createID: linkID}
	s := NewStaffService(repo, ttl, testLinkSecret)

	got, err := s.CreateStaff(context.Background(), domain.StaffCreate{
		Login:        "manager1",
		FirstName:    "  Ivan  ",
		PasswordHash: "should-be-cleared",
	})
	if err != nil {
		t.Fatalf("CreateStaff: %v", err)
	}
	if got.LinkID != linkID {
		t.Errorf("got linkID %v, want %v", got.LinkID, linkID)
	}
	if len(got.Secret) != 20 {
		t.Errorf("secret len = %d, want 20", len(got.Secret))
	}
	wantHash, err := cred.RefreshTokenHash(got.Secret, testLinkSecret)
	if err != nil {
		t.Fatal(err)
	}
	if repo.gotSecretHash != wantHash {
		t.Errorf("secret hash = %q, want %q", repo.gotSecretHash, wantHash)
	}
	if repo.gotCreate.FirstName != "Ivan" {
		t.Errorf("FirstName = %q, want Ivan", repo.gotCreate.FirstName)
	}
	if repo.gotCreate.PasswordHash != "" {
		t.Errorf("PasswordHash = %q, want empty", repo.gotCreate.PasswordHash)
	}
	if repo.gotTTL != ttl {
		t.Errorf("ttl = %v, want %v", repo.gotTTL, ttl)
	}
}

func TestStaffServiceCreateStaffErrors(t *testing.T) {
	boom := errors.New("boom")

	t.Run("validation fails before repo", func(t *testing.T) {
		repo := &fakeStaffRepo{}
		s := NewStaffService(repo, time.Hour, testLinkSecret)

		_, err := s.CreateStaff(context.Background(), domain.StaffCreate{})
		var ve *ValidationError
		if !errors.As(err, &ve) {
			t.Fatalf("got %v, want ValidationError", err)
		}
		if len(repo.calls) != 0 {
			t.Errorf("repo called on invalid input: %v", repo.calls)
		}
	})

	t.Run("repo fails", func(t *testing.T) {
		repo := &fakeStaffRepo{createErr: boom}
		s := NewStaffService(repo, time.Hour, testLinkSecret)

		if _, err := s.CreateStaff(context.Background(), domain.StaffCreate{
			FirstName: "Ivan",
		}); !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
	})
}

func TestStaffServiceUpdatePasswordAndDelegation(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	repo := &fakeStaffRepo{
		staff: domain.StaffSafe{ID: id, Login: domain.Some("mgr")},
		list:  []domain.StaffSafe{{ID: id}},
		creds: domain.StaffCredentials{ID: id},
	}
	s := NewStaffService(repo, time.Hour, testLinkSecret)

	if err := s.UpdatePassword(context.Background(), id, "newsecret1"); err != nil {
		t.Fatalf("UpdatePassword: %v", err)
	}
	if repo.gotPassHash == "" || repo.gotPassHash == "newsecret1" {
		t.Fatalf("invalid stored hash: %q", repo.gotPassHash)
	}
	ok, err := cred.CompareHashAndPassword(repo.gotPassHash, "newsecret1")
	if err != nil || !ok {
		t.Fatalf("hash verification failed: ok=%v err=%v", ok, err)
	}

	if got, err := s.GetStaffMe(context.Background(), id); err != nil || got.ID != id {
		t.Fatalf("GetStaffMe = %+v, %v", got, err)
	}
	if got, err := s.GetStaffByID(context.Background(), id); err != nil || got.ID != id {
		t.Fatalf("GetStaffByID = %+v, %v", got, err)
	}
	if got, err := s.GetStaffByLogin(context.Background(), "mgr"); err != nil || got.ID != id {
		t.Fatalf("GetStaffByLogin = %+v, %v", got, err)
	}
	if got, err := s.GetStaff(context.Background(), 0, 10, domain.StaffAll); err != nil || len(got) != 1 {
		t.Fatalf("GetStaff = %+v, %v", got, err)
	}
	if err := s.BlockStaff(context.Background(), id); err != nil {
		t.Fatalf("BlockStaff: %v", err)
	}
	if err := s.UnblockStaff(context.Background(), id); err != nil {
		t.Fatalf("UnblockStaff: %v", err)
	}
	if got, err := s.GetCredentials(context.Background(), "mgr"); err != nil || got.ID != id {
		t.Fatalf("GetCredentials = %+v, %v", got, err)
	}
}
