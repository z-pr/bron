//go:build integration

package repository

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/testutil"
)

func createStaffInTx(
	t *testing.T,
	ctx context.Context,
	sr *StaffRepository,
	c domain.StaffCreate,
) uuid.UUID {
	t.Helper()

	tx, err := sr.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)

	id, err := sr.CreateStaff(ctx, tx, c)
	if err != nil {
		t.Fatal(err)
	}

	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	return id
}

func TestStaffCreateGetAndConstraints(t *testing.T) {
	h := newHarness(t, liveTTL)
	login := testutil.UniqueLogin("mgr")

	id := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		Login:        login,
		FirstName:    "Ivan",
		PasswordHash: "",
	})

	byID, err := h.sr.GetStaffByID(h.ctx, id)
	if err != nil {
		t.Fatalf("GetStaffByID: %v", err)
	}
	if byID.ID != id || byID.Login != login || byID.FirstName != "Ivan" || byID.Status != domain.StaffPending {
		t.Fatalf("unexpected staff: %+v", byID)
	}

	byLogin, err := h.sr.GetStaffByLogin(h.ctx, login)
	if err != nil {
		t.Fatalf("GetStaffByLogin: %v", err)
	}
	if byLogin.ID != id {
		t.Errorf("got id %v, want %v", byLogin.ID, id)
	}

	if _, err := h.sr.GetStaffByID(h.ctx, uuid.New()); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("missing id err = %v, want ErrStaffNotFound", err)
	}
	if _, err := h.sr.GetStaffByLogin(h.ctx, "missing_login"); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("missing login err = %v, want ErrStaffNotFound", err)
	}

	tx, err := h.sr.Begin(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(h.ctx)

	_, err = h.sr.CreateStaff(h.ctx, tx, domain.StaffCreate{
		Login:     login,
		FirstName: "Duplicate",
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "uq_staff_login" {
		t.Errorf("duplicate login err = %v, want 23505 uq_staff_login", err)
	}
}

func TestStaffInvalidLoginCheckConstraint(t *testing.T) {
	h := newHarness(t, liveTTL)

	tx, err := h.sr.Begin(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(h.ctx)

	_, err = h.sr.CreateStaff(h.ctx, tx, domain.StaffCreate{
		Login:     "ab",
		FirstName: "Short",
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23514" || pgErr.ConstraintName != "ck_staff_login" {
		t.Errorf("short login err = %v, want 23514 ck_staff_login", err)
	}
}

func TestStaffAdminCredentialsAndPasswordUpdate(t *testing.T) {
	h := newHarness(t, liveTTL)
	adminLogin := testutil.UniqueLogin("adm")

	adminID, err := h.sr.CreateAdmin(h.ctx, domain.StaffCreate{
		Login:        adminLogin,
		FirstName:    "Admin",
		PasswordHash: "$argon2id$initial",
	})
	if err != nil {
		t.Fatalf("CreateAdmin: %v", err)
	}

	creds, err := h.sr.GetStaffCredentials(h.ctx, adminLogin)
	if err != nil {
		t.Fatalf("GetStaffCredentials: %v", err)
	}
	if creds.ID != adminID || creds.PasswordHash != "$argon2id$initial" || creds.Role != domain.RoleAdmin {
		t.Fatalf("unexpected creds: %+v", creds)
	}

	if err := h.sr.UpdateStaffPassword(h.ctx, adminID, "$argon2id$rotated"); err != nil {
		t.Fatalf("UpdateStaffPassword: %v", err)
	}

	creds, err = h.sr.GetStaffCredentials(h.ctx, adminLogin)
	if err != nil {
		t.Fatal(err)
	}
	if creds.PasswordHash != "$argon2id$rotated" {
		t.Errorf("hash = %q, want $argon2id$rotated", creds.PasswordHash)
	}

	pendingLogin := testutil.UniqueLogin("pend")
	pendingID := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		Login:     pendingLogin,
		FirstName: "Pending",
	})

	if _, err := h.sr.GetStaffCredentials(h.ctx, pendingLogin); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("pending creds err = %v, want ErrStaffNotFound", err)
	}
	if err := h.sr.UpdateStaffPassword(h.ctx, pendingID, "$argon2id$x"); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("pending update err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}
	if err := h.sr.UpdateStaffPassword(h.ctx, uuid.New(), "$argon2id$x"); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("missing update err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}
}

func TestStaffBlockUnblockAndListing(t *testing.T) {
	h := newHarness(t, liveTTL)
	admLogin := testutil.UniqueLogin("adm")
	mgrLogin := testutil.UniqueLogin("mgr")

	admID, err := h.sr.CreateAdmin(h.ctx, domain.StaffCreate{
		Login:        admLogin,
		FirstName:    "Admin",
		PasswordHash: "$argon2id$adm",
	})
	if err != nil {
		t.Fatal(err)
	}

	mgrID := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		Login:     mgrLogin,
		FirstName: "Manager",
	})

	if err := h.sr.BlockStaff(h.ctx, mgrID); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("block pending err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}

	if err := h.sr.BlockStaff(h.ctx, admID); err != nil {
		t.Fatalf("BlockStaff: %v", err)
	}
	if _, err := h.sr.GetStaffCredentials(h.ctx, admLogin); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("blocked creds err = %v, want ErrStaffNotFound", err)
	}
	if err := h.sr.BlockStaff(h.ctx, admID); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("double block err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}

	if err := h.sr.UnblockStaff(h.ctx, admID); err != nil {
		t.Fatalf("UnblockStaff: %v", err)
	}
	if err := h.sr.UnblockStaff(h.ctx, admID); !errors.Is(err, ErrStaffNotBlockedOrNotFound) {
		t.Errorf("double unblock err = %v, want ErrStaffNotBlockedOrNotFound", err)
	}

	all, err := h.sr.GetStaff(h.ctx, 0, ^uint64(0), domain.StaffAll)
	if err != nil {
		t.Fatalf("GetStaff: %v", err)
	}
	if len(all) != 2 || all[0].ID != admID || all[1].ID != mgrID {
		t.Fatalf("unexpected ordering/list: %+v", all)
	}

	pendingOnly, err := h.sr.GetStaff(h.ctx, 0, 10, []domain.StaffKind{domain.StaffPending})
	if err != nil {
		t.Fatal(err)
	}
	if len(pendingOnly) != 1 || pendingOnly[0].ID != mgrID {
		t.Fatalf("unexpected pending filter: %+v", pendingOnly)
	}
}

func TestUserAndAccountListings(t *testing.T) {
	h := newHarness(t, liveTTL)
	u1 := h.client(t)
	time.Sleep(5 * time.Millisecond)
	u2 := h.client(t)
	deleted := h.client(t)

	if err := h.r.DeleteUserPurge(h.ctx, deleted); err != nil {
		t.Fatal(err)
	}

	users, err := h.r.GetUsers(h.ctx, 0, ^uint64(0))
	if err != nil {
		t.Fatalf("GetUsers: %v", err)
	}
	if len(users) != 2 || users[0].ID != u2 || users[1].ID != u1 {
		t.Fatalf("unexpected users: %+v", users)
	}

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u1, 150.5); err != nil {
		t.Fatalf("TopUpAccountBalanceByUserID: %v", err)
	}

	accs, err := h.r.GetAccounts(h.ctx, 0, ^uint64(0))
	if err != nil {
		t.Fatalf("GetAccounts: %v", err)
	}
	if len(accs) != 3 {
		t.Fatalf("accounts len = %d, want 3", len(accs))
	}

	byUser, err := h.r.GetTopUpsByUserID(h.ctx, u1, 0, ^uint64(0))
	if err != nil {
		t.Fatalf("GetTopUpsByUserID: %v", err)
	}
	if len(byUser) != 1 || byUser[0].Amount != 150.5 {
		t.Fatalf("unexpected user topups: %+v", byUser)
	}

	byAcc, err := h.r.GetTopUpsByAccountID(h.ctx, byUser[0].AccountID, 0, ^uint64(0))
	if err != nil {
		t.Fatalf("GetTopUpsByAccountID: %v", err)
	}
	if len(byAcc) != 1 || byAcc[0].ID != byUser[0].ID {
		t.Fatalf("unexpected account topups: %+v", byAcc)
	}

	one, err := h.r.GetTopUp(h.ctx, byUser[0].ID)
	if err != nil {
		t.Fatalf("GetTopUp: %v", err)
	}
	if one.ID != byUser[0].ID {
		t.Errorf("topup id = %v, want %v", one.ID, byUser[0].ID)
	}

	if _, err := h.r.GetTopUp(h.ctx, uuid.New()); !errors.Is(err, ErrTopUpNotFound) {
		t.Errorf("missing topup err = %v, want ErrTopUpNotFound", err)
	}

	if _, err := h.r.CreateUserWithSession(h.ctx, domain.UserCreateDB{
		Email:        testutil.UniqueEmail(),
		Phone:        testutil.UniquePhone(),
		PasswordHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA",
		Name:         "Extra",
	}, testutil.UniqueToken("extra"), netip.MustParseAddr("127.0.0.1")); err != nil {
		t.Fatal(err)
	}
}
