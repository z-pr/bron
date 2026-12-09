package service

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type fakeUser struct {
	gotUpdate    domain.UserUpdate
	getErr       error
	updateErr    error
	passErr      error
	deleteErr    error
	topUpErr     error
	gotPassHash  string
	calls        []string
	profile      domain.UserSafe
	gotPrincipal uuid.UUID
	gotTopUp     float64
}

func (f *fakeUser) GetUserByIDPurge(
	context.Context,
	uuid.UUID,
) (domain.UserSafe, error) {
	f.calls = append(f.calls, "GetUserByIDPurge")
	return f.profile, f.getErr
}

func (f *fakeUser) UpdateUserPurge(
	_ context.Context,
	_ uuid.UUID,
	u domain.UserUpdate,
) error {
	f.calls = append(f.calls, "UpdateUserPurge")
	f.gotUpdate = u
	return f.updateErr
}

func (f *fakeUser) UpdatePasswordAndRevokeSessions(
	_ context.Context,
	_ uuid.UUID,
	hash string,
) error {
	f.calls = append(f.calls, "UpdatePasswordAndRevokeSessions")
	f.gotPassHash = hash
	return f.passErr
}

func (f *fakeUser) DeleteUserPurge(context.Context, uuid.UUID) error {
	f.calls = append(f.calls, "DeleteUserPurge")
	return f.deleteErr
}

func (f *fakeUser) GetSessionSafe(
	_ context.Context,
	_ uuid.UUID,
	principalID uuid.UUID,
) (domain.SessionSafe, error) {
	f.calls = append(f.calls, "GetSessionSafe")
	f.gotPrincipal = principalID
	return domain.SessionSafe{}, nil
}

func (f *fakeUser) GetUserSessionsPurge(
	context.Context, uuid.UUID, uint64, uint64,
) ([]domain.SessionList, error) {
	f.calls = append(f.calls, "GetUserSessionsPurge")
	return nil, nil
}

func (f *fakeUser) GetUsers(
	context.Context, uint64, uint64,
) ([]domain.UserSafe, error) {
	f.calls = append(f.calls, "GetUsers")
	return nil, nil
}

func (f *fakeUser) GetUserAccount(
	context.Context, uuid.UUID,
) (domain.AccountSafe, error) {
	f.calls = append(f.calls, "GetUserAccount")
	return domain.AccountSafe{}, nil
}

func (f *fakeUser) TopUpAccountBalanceByUserID(
	_ context.Context,
	_ uuid.UUID,
	amount float64,
) error {
	f.calls = append(f.calls, "TopUpAccountBalanceByUserID")
	f.gotTopUp = amount
	return f.topUpErr
}

func (f *fakeUser) GetAccountBalanceByUserID(
	context.Context, uuid.UUID,
) (float64, error) {
	f.calls = append(f.calls, "GetAccountBalanceByUserID")
	return 0, nil
}

func (f *fakeUser) GetAccounts(
	context.Context, uint64, uint64,
) ([]domain.Account, error) {
	f.calls = append(f.calls, "GetAccounts")
	return nil, nil
}

func (f *fakeUser) GetUserTopUp(
	context.Context, uuid.UUID, uuid.UUID,
) (domain.TopUp, error) {
	f.calls = append(f.calls, "GetUserTopUp")
	return domain.TopUp{}, nil
}

func (f *fakeUser) GetTopUp(context.Context, uuid.UUID) (domain.TopUp, error) {
	f.calls = append(f.calls, "GetTopUp")
	return domain.TopUp{}, nil
}

func (f *fakeUser) GetTopUpsByUserID(
	context.Context, uuid.UUID, uint64, uint64,
) ([]domain.TopUp, error) {
	f.calls = append(f.calls, "GetTopUpsByUserID")
	return nil, nil
}

func (f *fakeUser) GetTopUpsByAccountID(
	context.Context, uuid.UUID, uint64, uint64,
) ([]domain.TopUp, error) {
	f.calls = append(f.calls, "GetTopUpsByAccountID")
	return nil, nil
}

var userID = uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")

func TestUpdatePasswordStoresHashAndRevokes(t *testing.T) {
	repo := &fakeUser{}
	s := NewUserService(repo)

	if err := s.UpdatePassword(
		context.Background(),
		userID,
		"newpassword1",
	); err != nil {
		t.Fatal(err)
	}

	if len(repo.calls) != 1 ||
		repo.calls[0] != "UpdatePasswordAndRevokeSessions" {
		t.Fatalf("calls = %v", repo.calls)
	}
	if len(repo.gotPassHash) == 0 || repo.gotPassHash == "newpassword1" {
		t.Errorf("plaintext or empty hash stored: %q", repo.gotPassHash)
	}
}

func TestUpdatePasswordPropagatesStorageError(t *testing.T) {
	boom := errors.New("connection refused")
	s := NewUserService(&fakeUser{passErr: boom})

	if err := s.UpdatePassword(
		context.Background(),
		userID,
		"newpassword1",
	); !errors.Is(
		err,
		boom,
	) {
		t.Fatalf("got %v, want the storage error", err)
	}
}

func TestUpdateUserPurgePassesValuesThrough(t *testing.T) {
	repo := &fakeUser{}
	s := NewUserService(repo)

	email := "anna@example.com"
	phone := "9161234567"
	name := "Анна"

	err := s.UpdateUserPurge(context.Background(), userID, domain.UserUpdate{
		Email: domain.Some(email), Phone: domain.Some(phone), Name: domain.Some(name),
	})
	if err != nil {
		t.Fatal(err)
	}

	got := repo.gotUpdate
	if !got.Email.Valid || got.Email.Val != email {
		t.Errorf("email = %v, want %q", got.Email, email)
	}
	if !got.Phone.Valid || got.Phone.Val != phone {
		t.Errorf("phone = %v, want %q", got.Phone, phone)
	}
	if !got.Name.Valid || got.Name.Val != name {
		t.Errorf("name = %v, want %q", got.Name, name)
	}
}

func TestUpdateUserPurgeLeavesAbsentFieldsNil(t *testing.T) {
	repo := &fakeUser{}
	s := NewUserService(repo)

	if err := s.UpdateUserPurge(
		context.Background(),
		userID,
		domain.UserUpdate{Name: domain.Some("Анна")},
	); err != nil {
		t.Fatal(err)
	}
	if repo.gotUpdate.Email.Valid || repo.gotUpdate.Phone.Valid {
		t.Fatalf("absent fields were filled in: %+v", repo.gotUpdate)
	}
}

func TestGetSessionReadsThroughSafeVariant(t *testing.T) {
	repo := &fakeUser{}
	s := NewUserService(repo)

	want := userID
	if _, err := s.GetSession(
		context.Background(),
		want,
		want,
	); err != nil {
		t.Fatal(err)
	}
	if len(repo.calls) != 1 || repo.calls[0] != "GetSessionSafe" {
		t.Fatalf("calls = %v", repo.calls)
	}
	if repo.gotPrincipal != want {
		t.Errorf("principal = %v, want the token subject %v", repo.gotPrincipal, want)
	}
}

func TestTopUpAccountBalanceByUserID(t *testing.T) {
	repo := &fakeUser{}
	s := NewUserService(repo)

	if err := s.TopUpAccountBalanceByUserID(
		context.Background(),
		userID,
		500,
	); err != nil {
		t.Fatal(err)
	}
	if len(repo.calls) != 1 || repo.calls[0] != "TopUpAccountBalanceByUserID" {
		t.Fatalf("calls = %v", repo.calls)
	}
	if repo.gotTopUp != 500 {
		t.Errorf("amount = %v, want 500", repo.gotTopUp)
	}

	boom := errors.New("connection refused")
	sErr := NewUserService(&fakeUser{topUpErr: boom})
	if err := sErr.TopUpAccountBalanceByUserID(
		context.Background(),
		userID,
		100,
	); !errors.Is(err, boom) {
		t.Fatalf("got %v, want %v", err, boom)
	}
}
