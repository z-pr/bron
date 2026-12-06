package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/repository"
)

// fakeAdmin implements AdminRepository. It records writes so the tests can prove
// EnsureAdmin only touches storage when the environment really differs.
type fakeAdmin struct {
	existing *domain.StaffCredentials
	getErr   error
	createID uuid.UUID

	gotLogin     string
	gotFirstName string
	gotHash      string
	updatedHash  string
	calls        []string
}

func (f *fakeAdmin) GetStaffCredentials(_ context.Context, login string) (domain.StaffCredentials, error) {
	f.calls = append(f.calls, "GetStaffCredentials")
	if f.getErr != nil {
		return domain.StaffCredentials{}, f.getErr
	}
	if f.existing == nil {
		return domain.StaffCredentials{}, repository.ErrStaffNotFound
	}
	return *f.existing, nil
}

func (f *fakeAdmin) CreateAdmin(_ context.Context, c domain.StaffCreate) (uuid.UUID, error) {
	f.calls = append(f.calls, "CreateAdmin")
	f.gotLogin, f.gotFirstName, f.gotHash = c.Login, c.FirstName, c.PasswordHash
	return f.createID, nil
}

func (f *fakeAdmin) UpdateStaffPassword(_ context.Context, _ uuid.UUID, hash string) error {
	f.calls = append(f.calls, "UpdateStaffPassword")
	f.updatedHash = hash
	return nil
}

const adminPass = "longenoughpassword"

func TestEnsureAdminCreatesWhenAbsent(t *testing.T) {
	repo := &fakeAdmin{createID: uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")}

	changed, err := EnsureAdmin(context.Background(), repo, "superadmin", adminPass)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Error("want changed=true after creating the row")
	}
	if repo.gotLogin != "superadmin" {
		t.Errorf("login = %q", repo.gotLogin)
	}
	if repo.gotFirstName != "Admin" {
		t.Errorf("first_name = %q, want Admin", repo.gotFirstName)
	}
	if !strings.HasPrefix(repo.gotHash, "$argon2id$") {
		t.Errorf("plaintext or missing hash stored: %q", repo.gotHash)
	}
	if repo.gotHash == adminPass {
		t.Error("the environment password was stored verbatim")
	}
}

func TestEnsureAdminIsSilentWhenNothingDiffers(t *testing.T) {
	hash := hashOf(t, adminPass)
	repo := &fakeAdmin{existing: &domain.StaffCredentials{
		ID:           uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642"),
		PasswordHash: hash,
	}}

	changed, err := EnsureAdmin(context.Background(), repo, "superadmin", adminPass)
	if err != nil {
		t.Fatal(err)
	}
	if changed {
		t.Error("an unchanged account must not be rewritten")
	}
	if len(repo.calls) != 1 {
		t.Fatalf("calls = %v, want only the lookup", repo.calls)
	}
}

// Rotating the admin password is editing one environment variable and
// restarting; the stored hash has to follow.
func TestEnsureAdminRehashesOnPasswordChange(t *testing.T) {
	repo := &fakeAdmin{existing: &domain.StaffCredentials{
		ID:           uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642"),
		PasswordHash: hashOf(t, "someOldPassword1"),
	}}

	changed, err := EnsureAdmin(context.Background(), repo, "superadmin", adminPass)
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Error("want changed=true after a password rotation")
	}
	if repo.updatedHash == "" || repo.updatedHash == adminPass {
		t.Errorf("stored hash = %q", repo.updatedHash)
	}

	ok, err := cred.CompareHashAndPassword(repo.updatedHash, adminPass)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Error("the new hash does not match the environment password")
	}
}

// Nothing configured is the normal development state, not an error.
func TestEnsureAdminWithoutConfiguration(t *testing.T) {
	for _, tc := range []struct{ login, password string }{
		{login: "", password: ""},
		{login: "superadmin", password: ""},
		{login: "", password: adminPass},
	} {
		repo := &fakeAdmin{}

		changed, err := EnsureAdmin(context.Background(), repo, tc.login, tc.password)
		if err != nil {
			t.Fatalf("login=%q: %v", tc.login, err)
		}
		if changed {
			t.Errorf("login=%q: wrote to storage", tc.login)
		}
		if len(repo.calls) != 0 {
			t.Errorf("login=%q: calls = %v", tc.login, repo.calls)
		}
	}
}

// A storage failure must not be taken for "no such row", or every restart would
// attempt to create a second admin.
func TestEnsureAdminPropagatesStorageError(t *testing.T) {
	boom := errors.New("connection refused")
	repo := &fakeAdmin{getErr: boom}

	changed, err := EnsureAdmin(context.Background(), repo, "superadmin", adminPass)
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want the storage error", err)
	}
	if changed {
		t.Error("changed reported on failure")
	}
	if len(repo.calls) != 1 {
		t.Fatalf("calls = %v, want no writes", repo.calls)
	}
}

func TestEnsureAdminPropagatesCreateError(t *testing.T) {
	boom := errors.New("duplicate key value violates unique constraint")

	// The lookup finds nothing, so the create path runs and then fails.
	failing := &createFails{fakeAdmin: &fakeAdmin{}, err: boom}

	changed, err := EnsureAdmin(context.Background(), failing, "superadmin", adminPass)
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want the create error", err)
	}
	if changed {
		t.Error("changed reported on failure")
	}
}

// createFails is a fakeAdmin whose insert fails, which is how a second admin row
// would surface.
type createFails struct {
	*fakeAdmin
	err error
}

func (c *createFails) CreateAdmin(context.Context, domain.StaffCreate) (uuid.UUID, error) {
	return uuid.Nil(), c.err
}
