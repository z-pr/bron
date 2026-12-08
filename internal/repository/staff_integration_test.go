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
	alr := NewActivationLinkRepository(h.p)

	id := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		FirstName: "Ivan",
	})

	byID, err := h.sr.GetStaffByID(h.ctx, id)
	if err != nil {
		t.Fatalf("GetStaffByID: %v", err)
	}
	if byID.ID != id || byID.Login.Valid || byID.FirstName != "Ivan" || byID.Status != domain.StaffPending {
		t.Fatalf("unexpected staff: %+v", byID)
	}

	linkID, err := alr.CreateActivationLink(h.ctx, id, "hash-act-1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	login := testutil.UniqueLogin("mgr")
	if _, _, err := alr.ActivateLink(h.ctx, linkID, "hash-act-1", login, "$argon2id$hash"); err != nil {
		t.Fatalf("ActivateLink: %v", err)
	}

	byLogin, err := h.sr.GetStaffByLogin(h.ctx, login)
	if err != nil {
		t.Fatalf("GetStaffByLogin: %v", err)
	}
	if byLogin.ID != id || !byLogin.Login.Valid || byLogin.Login.Val != login {
		t.Errorf("got %+v, want id=%v login=%s", byLogin, id, login)
	}

	if _, err := h.sr.GetStaffByID(h.ctx, uuid.New()); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("missing id err = %v, want ErrStaffNotFound", err)
	}
	if _, err := h.sr.GetStaffByLogin(h.ctx, "missing_login"); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("missing login err = %v, want ErrStaffNotFound", err)
	}

	_, err = h.sr.CreateAdmin(h.ctx, domain.StaffCreate{
		Login:        login,
		FirstName:    "Duplicate",
		PasswordHash: "$argon2id$dup",
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "uq_staff_login" {
		t.Errorf("duplicate login err = %v, want 23505 uq_staff_login", err)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"INSERT INTO staff (first_name, status, password_hash) VALUES ('NoLogin', 'activated', '$argon2id$x')",
	); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ck_staff_activated_login" {
		t.Errorf("activated without login err = %v, want ck_staff_activated_login", err)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"INSERT INTO staff (login, first_name, status) VALUES ($1, 'NoPass', 'activated')",
		testutil.UniqueLogin("nopass"),
	); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ck_staff_activated_password_hash" {
		t.Errorf("activated without password err = %v, want ck_staff_activated_password_hash", err)
	}
}

func TestStaffInvalidLoginCheckConstraint(t *testing.T) {
	h := newHarness(t, liveTTL)

	_, err := h.sr.CreateAdmin(h.ctx, domain.StaffCreate{
		Login:        "ab",
		FirstName:    "Short",
		PasswordHash: "$argon2id$short",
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

	me, err := h.sr.GetStaffMe(h.ctx, adminID)
	if err != nil {
		t.Fatalf("GetStaffMe: %v", err)
	}
	if me.ID != adminID || !me.Login.Valid || me.Login.Val != adminLogin {
		t.Fatalf("unexpected GetStaffMe: %+v", me)
	}

	if _, err := h.sr.GetStaffByID(h.ctx, adminID); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("admin GetStaffByID err = %v, want ErrStaffNotFound", err)
	}
	if _, err := h.sr.GetStaffByLogin(h.ctx, adminLogin); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("admin GetStaffByLogin err = %v, want ErrStaffNotFound", err)
	}

	pendingID := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		FirstName: "Pending",
	})

	if err := h.sr.UpdateStaffPassword(h.ctx, pendingID, "$argon2id$x"); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("pending update err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}
	if err := h.sr.UpdateStaffPassword(h.ctx, uuid.New(), "$argon2id$x"); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("missing update err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}
}

func TestStaffBlockUnblockAndListing(t *testing.T) {
	h := newHarness(t, liveTTL)
	alr := NewActivationLinkRepository(h.p)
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

	pendID := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		FirstName: "PendingMgr",
	})
	mgrID := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		FirstName: "Manager",
	})

	if err := h.sr.BlockStaff(h.ctx, pendID); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("block pending err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}

	if err := h.sr.BlockStaff(h.ctx, admID); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("block admin err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}
	if err := h.sr.UnblockStaff(h.ctx, admID); !errors.Is(err, ErrStaffNotBlockedOrNotFound) {
		t.Errorf("unblock admin err = %v, want ErrStaffNotBlockedOrNotFound", err)
	}

	linkID, err := alr.CreateActivationLink(h.ctx, mgrID, "mgr-hash", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := alr.ActivateLink(h.ctx, linkID, "mgr-hash", mgrLogin, "$argon2id$mgr"); err != nil {
		t.Fatal(err)
	}

	if err := h.sr.BlockStaff(h.ctx, mgrID); err != nil {
		t.Fatalf("BlockStaff: %v", err)
	}
	if _, err := h.sr.GetStaffCredentials(h.ctx, mgrLogin); !errors.Is(err, ErrStaffNotFound) {
		t.Errorf("blocked creds err = %v, want ErrStaffNotFound", err)
	}
	if err := h.sr.BlockStaff(h.ctx, mgrID); !errors.Is(err, ErrStaffNotActivatedOrNotFound) {
		t.Errorf("double block err = %v, want ErrStaffNotActivatedOrNotFound", err)
	}

	if err := h.sr.UnblockStaff(h.ctx, mgrID); err != nil {
		t.Fatalf("UnblockStaff: %v", err)
	}
	if err := h.sr.UnblockStaff(h.ctx, mgrID); !errors.Is(err, ErrStaffNotBlockedOrNotFound) {
		t.Errorf("double unblock err = %v, want ErrStaffNotBlockedOrNotFound", err)
	}

	all, err := h.sr.GetStaff(h.ctx, 0, 100, domain.StaffAll)
	if err != nil {
		t.Fatalf("GetStaff: %v", err)
	}
	if len(all) != 2 || all[0].ID != mgrID || all[1].ID != pendID {
		t.Fatalf("unexpected ordering/list: %+v", all)
	}

	pendingOnly, err := h.sr.GetStaff(h.ctx, 0, 10, []domain.StaffKind{domain.StaffPending})
	if err != nil {
		t.Fatal(err)
	}
	if len(pendingOnly) != 1 || pendingOnly[0].ID != pendID {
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

	users, err := h.r.GetUsers(h.ctx, 0, 100)
	if err != nil {
		t.Fatalf("GetUsers: %v", err)
	}
	if len(users) != 2 || users[0].ID != u2 || users[1].ID != u1 {
		t.Fatalf("unexpected users: %+v", users)
	}

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u1, 150.5); err != nil {
		t.Fatalf("TopUpAccountBalanceByUserID: %v", err)
	}

	accs, err := h.r.GetAccounts(h.ctx, 0, 100)
	if err != nil {
		t.Fatalf("GetAccounts: %v", err)
	}
	if len(accs) != 3 {
		t.Fatalf("accounts len = %d, want 3", len(accs))
	}

	byUser, err := h.r.GetTopUpsByUserID(h.ctx, u1, 0, 100)
	if err != nil {
		t.Fatalf("GetTopUpsByUserID: %v", err)
	}
	if len(byUser) != 1 || byUser[0].Amount != 150.5 {
		t.Fatalf("unexpected user topups: %+v", byUser)
	}

	byAcc, err := h.r.GetTopUpsByAccountID(h.ctx, byUser[0].AccountID, 0, 100)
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
