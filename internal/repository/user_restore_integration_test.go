//go:build integration

package repository

import (
	"errors"
	"net/netip"
	"testing"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/testutil"
)

func TestGetDeletedCredentialsAndRestoreUser(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)
	h.session(t, owner, "203.0.113.10")

	user, err := h.r.GetUserByIDPurge(h.ctx, owner)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := h.r.GetDeletedCredentials(h.ctx, user.Email); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("active user GetDeletedCredentials err = %v, want ErrUserNotFound", err)
	}
	if _, err := h.r.GetDeletedCredentials(h.ctx, testutil.UniqueEmail()); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown user GetDeletedCredentials err = %v, want ErrUserNotFound", err)
	}
	if err := h.r.RestoreUser(h.ctx, owner, "$argon2id$new"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("active user RestoreUser err = %v, want ErrUserNotFound", err)
	}
	if err := h.r.RestoreUser(h.ctx, uuid.New(), "$argon2id$new"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("unknown user RestoreUser err = %v, want ErrUserNotFound", err)
	}

	if err := h.r.DeleteUserPurge(h.ctx, owner); err != nil {
		t.Fatal(err)
	}

	byEmail, err := h.r.GetDeletedCredentials(h.ctx, user.Email)
	if err != nil {
		t.Fatalf("GetDeletedCredentials by email: %v", err)
	}
	if byEmail.ID != owner {
		t.Errorf("got id %v, want %v", byEmail.ID, owner)
	}

	byPhone, err := h.r.GetDeletedCredentials(h.ctx, user.Phone)
	if err != nil {
		t.Fatalf("GetDeletedCredentials by phone: %v", err)
	}
	if byPhone.ID != owner {
		t.Errorf("got id %v, want %v", byPhone.ID, owner)
	}

	if err := h.r.RestoreUser(h.ctx, owner, "$argon2id$restored"); err != nil {
		t.Fatalf("RestoreUser: %v", err)
	}

	if _, err := h.r.GetDeletedCredentials(h.ctx, user.Email); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("restored user GetDeletedCredentials err = %v, want ErrUserNotFound", err)
	}

	restored, err := h.r.GetUserByIDPurge(h.ctx, owner)
	if err != nil {
		t.Fatalf("GetUserByIDPurge after restore: %v", err)
	}
	if restored.PurgeAt.Valid {
		t.Errorf("PurgeAt = %v, want invalid", restored.PurgeAt)
	}

	creds, err := h.r.GetCredentials(h.ctx, user.Email)
	if err != nil {
		t.Fatalf("GetCredentials after restore: %v", err)
	}
	if creds.PasswordHash != "$argon2id$restored" {
		t.Errorf("PasswordHash = %q, want $argon2id$restored", creds.PasswordHash)
	}

	if got := h.liveSessions(t, owner); got != 0 {
		t.Errorf("live sessions = %d, want 0 after restore", got)
	}
}

func TestRestoreRejectsExpiredGraceWindow(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	user, err := h.r.GetUserByIDPurge(h.ctx, owner)
	if err != nil {
		t.Fatal(err)
	}

	if err := h.r.DeleteUserPurge(h.ctx, owner); err != nil {
		t.Fatal(err)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"UPDATE users SET purge_at = created_at + interval '1 microsecond' WHERE id = $1",
		owner,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := h.r.GetDeletedCredentials(h.ctx, user.Email); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expired grace GetDeletedCredentials err = %v, want ErrUserNotFound", err)
	}
	if err := h.r.RestoreUser(h.ctx, owner, "$argon2id$new"); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("expired grace RestoreUser err = %v, want ErrUserNotFound", err)
	}
}

func TestPurgeExpiredUsers(t *testing.T) {
	h := newHarness(t, liveTTL)
	activeUser := h.client(t)
	graceUser := h.client(t)
	expiredUser := h.client(t)

	expiredProfile, err := h.r.GetUserByIDPurge(h.ctx, expiredUser)
	if err != nil {
		t.Fatal(err)
	}

	if err := h.r.DeleteUserPurge(h.ctx, graceUser); err != nil {
		t.Fatal(err)
	}
	if err := h.r.DeleteUserPurge(h.ctx, expiredUser); err != nil {
		t.Fatal(err)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"UPDATE users SET purge_at = created_at + interval '1 microsecond' WHERE id = $1",
		expiredUser,
	); err != nil {
		t.Fatal(err)
	}

	n, err := h.r.PurgeExpiredUsers(h.ctx)
	if err != nil {
		t.Fatalf("PurgeExpiredUsers: %v", err)
	}
	if n != 1 {
		t.Fatalf("PurgeExpiredUsers count = %d, want 1", n)
	}

	n2, err := h.r.PurgeExpiredUsers(h.ctx)
	if err != nil {
		t.Fatalf("PurgeExpiredUsers second run: %v", err)
	}
	if n2 != 0 {
		t.Fatalf("PurgeExpiredUsers second run count = %d, want 0", n2)
	}

	var (
		firstName string
		nullPII   bool
		purged    bool
	)
	if err := h.p.QueryRow(
		h.ctx,
		`SELECT first_name,
			email IS NULL AND phone_number IS NULL AND password_hash IS NULL,
			purged_at IS NOT NULL
		FROM users WHERE id = $1`,
		expiredUser,
	).Scan(&firstName, &nullPII, &purged); err != nil {
		t.Fatal(err)
	}
	if firstName != "Deleted" || !nullPII || !purged {
		t.Errorf("expired user state = (%q, nullPII=%v, purged=%v)", firstName, nullPII, purged)
	}

	if sessCount := h.count(t, "SELECT count(*) FROM sessions WHERE principal_id = $1", expiredUser); sessCount != 0 {
		t.Errorf("expired user sessions = %d, want 0", sessCount)
	}

	if _, err := h.r.CreateUserWithSession(h.ctx, domain.UserCreateDB{
		Email:        expiredProfile.Email,
		Phone:        expiredProfile.Phone,
		PasswordHash: "$argon2id$reused",
		Name:         "New Owner",
	}, testutil.UniqueToken("reuse"), netip.MustParseAddr("203.0.113.20")); err != nil {
		t.Errorf("re-registering freed email/phone failed: %v", err)
	}

	if _, err := h.r.GetUserByIDPurge(h.ctx, activeUser); err != nil {
		t.Errorf("activeUser affected: %v", err)
	}

	var gracePurged bool
	if err := h.p.QueryRow(
		h.ctx,
		"SELECT purged_at IS NOT NULL FROM users WHERE id = $1",
		graceUser,
	).Scan(&gracePurged); err != nil {
		t.Fatal(err)
	}
	if gracePurged {
		t.Error("graceUser was purged before grace period ended")
	}
	if graceSess := h.count(t, "SELECT count(*) FROM sessions WHERE principal_id = $1", graceUser); graceSess != 1 {
		t.Errorf("graceUser sessions = %d, want 1", graceSess)
	}
}
