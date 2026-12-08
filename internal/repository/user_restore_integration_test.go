//go:build integration

package repository

import (
	"errors"
	"testing"
	"uuid"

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
