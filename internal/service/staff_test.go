package service

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

const testLinkSecret = "test-link-secret-0123456789abcdef"

type fakeTx struct {
	pgx.Tx
	committed  bool
	rolledBack bool
	commitErr  error
}

func (f *fakeTx) Commit(context.Context) error {
	if f.commitErr != nil {
		return f.commitErr
	}
	f.committed = true
	return nil
}

func (f *fakeTx) Rollback(context.Context) error {
	f.rolledBack = true
	return nil
}

type fakeStaffRepo struct {
	tx          *fakeTx
	beginErr    error
	createID    uuid.UUID
	createErr   error
	gotCreate   domain.StaffCreate
	updateErr   error
	gotPassHash string
	staff       domain.StaffSafe
	getErr      error
	list        []domain.StaffSafe
	listErr     error
	blockErr    error
	unblockErr  error
	creds       domain.StaffCredentials
	credsErr    error
	calls       []string
}

func (f *fakeStaffRepo) Begin(context.Context) (pgx.Tx, error) {
	f.calls = append(f.calls, "Begin")
	if f.beginErr != nil {
		return nil, f.beginErr
	}
	return f.tx, nil
}

func (f *fakeStaffRepo) CreateStaff(
	_ context.Context,
	_ pgx.Tx,
	c domain.StaffCreate,
) (uuid.UUID, error) {
	f.calls = append(f.calls, "CreateStaff")
	f.gotCreate = c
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

type fakeLinkCreator struct {
	linkID        uuid.UUID
	err           error
	gotStaffID    uuid.UUID
	gotSecretHash string
	gotTTL        time.Duration
	called        bool
}

func (f *fakeLinkCreator) CreateActivationLinkTx(
	_ context.Context,
	_ pgx.Tx,
	staffID uuid.UUID,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	f.called = true
	f.gotStaffID = staffID
	f.gotSecretHash = secretHash
	f.gotTTL = ttl
	return f.linkID, f.err
}

func TestStaffServiceCreateStaff(t *testing.T) {
	staffID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	linkID := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b643")
	ttl := 24 * time.Hour

	tx := &fakeTx{}
	repo := &fakeStaffRepo{tx: tx, createID: staffID}
	links := &fakeLinkCreator{linkID: linkID}
	s := NewStaffService(repo, links, ttl, testLinkSecret)

	got, err := s.CreateStaff(context.Background(), domain.StaffCreate{
		Login:        "manager1",
		FirstName:    "Ivan",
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
	if links.gotSecretHash != wantHash {
		t.Errorf("secret hash = %q, want %q", links.gotSecretHash, wantHash)
	}
	if repo.gotCreate.PasswordHash != "" {
		t.Errorf("PasswordHash = %q, want empty", repo.gotCreate.PasswordHash)
	}
	if !links.called || links.gotStaffID != staffID || links.gotTTL != ttl {
		t.Errorf("unexpected link creator call: %+v", links)
	}
	if !tx.committed {
		t.Error("transaction was not committed")
	}
}

func TestStaffServiceCreateStaffErrors(t *testing.T) {
	boom := errors.New("boom")

	t.Run("begin fails", func(t *testing.T) {
		repo := &fakeStaffRepo{beginErr: boom}
		links := &fakeLinkCreator{}
		s := NewStaffService(repo, links, time.Hour, testLinkSecret)

		if _, err := s.CreateStaff(context.Background(), domain.StaffCreate{}); !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
		if links.called {
			t.Error("link creator called after begin failure")
		}
	})

	t.Run("create staff fails", func(t *testing.T) {
		tx := &fakeTx{}
		repo := &fakeStaffRepo{tx: tx, createErr: boom}
		links := &fakeLinkCreator{}
		s := NewStaffService(repo, links, time.Hour, testLinkSecret)

		if _, err := s.CreateStaff(context.Background(), domain.StaffCreate{}); !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
		if links.called {
			t.Error("link creator called after create failure")
		}
		if !tx.rolledBack || tx.committed {
			t.Errorf("tx state committed=%v rolledBack=%v", tx.committed, tx.rolledBack)
		}
	})

	t.Run("create link fails", func(t *testing.T) {
		tx := &fakeTx{}
		repo := &fakeStaffRepo{tx: tx}
		links := &fakeLinkCreator{err: boom}
		s := NewStaffService(repo, links, time.Hour, testLinkSecret)

		if _, err := s.CreateStaff(context.Background(), domain.StaffCreate{}); !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
		if !tx.rolledBack || tx.committed {
			t.Errorf("tx state committed=%v rolledBack=%v", tx.committed, tx.rolledBack)
		}
	})

	t.Run("commit fails", func(t *testing.T) {
		tx := &fakeTx{commitErr: boom}
		repo := &fakeStaffRepo{tx: tx}
		links := &fakeLinkCreator{linkID: uuid.New()}
		s := NewStaffService(repo, links, time.Hour, testLinkSecret)

		if _, err := s.CreateStaff(context.Background(), domain.StaffCreate{}); !errors.Is(err, boom) {
			t.Fatalf("got %v, want boom", err)
		}
		if !tx.rolledBack {
			t.Error("tx was not rolled back on commit failure")
		}
	})
}

func TestStaffServiceUpdatePasswordAndDelegation(t *testing.T) {
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	mgrLogin := "mgr"
	repo := &fakeStaffRepo{
		staff: domain.StaffSafe{ID: id, Login: &mgrLogin},
		list:  []domain.StaffSafe{{ID: id}},
		creds: domain.StaffCredentials{ID: id},
	}
	s := NewStaffService(repo, &fakeLinkCreator{}, time.Hour, testLinkSecret)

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
