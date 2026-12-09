//go:build integration

package repository

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/testutil"
)

func TestActivationLinkCreateDuplicateAndRevoke(t *testing.T) {
	h := newHarness(t, liveTTL)
	alr := NewActivationLinkRepository(h.p)

	staffID := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		FirstName: "Link",
	})

	tx, err := h.sr.Begin(h.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(h.ctx)

	link1, err := alr.CreateActivationLinkTx(h.ctx, tx, staffID, "hash-1", time.Hour)
	if err != nil {
		t.Fatalf("CreateActivationLinkTx: %v", err)
	}
	if err := tx.Commit(h.ctx); err != nil {
		t.Fatal(err)
	}

	if _, err := alr.CreateActivationLink(h.ctx, uuid.New(), "hash-missing", time.Hour); !errors.Is(err, ErrStaffNotPendingOrNotFound) {
		t.Errorf("missing staff err = %v, want ErrStaffNotPendingOrNotFound", err)
	}

	if _, err := alr.CreateActivationLink(h.ctx, staffID, "hash-dup", time.Hour); !errors.Is(err, ErrActivationLinkAlreadyExists) {
		t.Errorf("duplicate link err = %v, want ErrActivationLinkAlreadyExists", err)
	}

	got, err := alr.GetStaffActivationLink(h.ctx, link1, staffID)
	if err != nil {
		t.Fatalf("GetStaffActivationLink: %v", err)
	}
	if got.ID != link1 || got.StaffID != staffID || got.Status != domain.ActivationLinkPending {
		t.Fatalf("unexpected link: %+v", got)
	}

	if _, err := alr.GetStaffActivationLink(h.ctx, link1, uuid.New()); !errors.Is(err, ErrActivationLinkNotFound) {
		t.Errorf("wrong staff err = %v, want ErrActivationLinkNotFound", err)
	}

	if err := alr.RevokeActivationLink(h.ctx, link1, staffID); err != nil {
		t.Fatalf("RevokeActivationLink: %v", err)
	}
	gotRevoked, err := alr.GetStaffActivationLink(h.ctx, link1, staffID)
	if err != nil {
		t.Fatal(err)
	}
	if gotRevoked.Status != domain.ActivationLinkRevoked || !gotRevoked.RevokedAt.Valid {
		t.Errorf("revoked link = %+v, want revoked with revoked_at", gotRevoked)
	}
	if err := alr.RevokeActivationLink(h.ctx, link1, staffID); !errors.Is(err, ErrActivationLinkNotFound) {
		t.Errorf("double revoke err = %v, want ErrActivationLinkNotFound", err)
	}

	link2, err := alr.CreateActivationLink(h.ctx, staffID, "hash-2", time.Hour)
	if err != nil {
		t.Fatalf("recreate after revoke: %v", err)
	}

	links, err := alr.GetStaffActivationLinks(h.ctx, staffID, 0, 100, domain.ActivationLinkAll)
	if err != nil {
		t.Fatalf("GetStaffActivationLinks: %v", err)
	}
	if len(links) != 2 || links[0].ID != link2 || links[1].ID != link1 {
		t.Fatalf("unexpected links list: %+v", links)
	}

	revokedOnly, err := alr.GetStaffActivationLinks(h.ctx, staffID, 0, 10, []domain.ActivationLinkStatus{domain.ActivationLinkRevoked})
	if err != nil {
		t.Fatal(err)
	}
	if len(revokedOnly) != 1 || revokedOnly[0].ID != link1 {
		t.Fatalf("unexpected revoked filter: %+v", revokedOnly)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"UPDATE activation_links SET created_at = now() - interval '2 hours', expires_at = now() - interval '1 hour' WHERE id = $1",
		link2,
	); err != nil {
		t.Fatal(err)
	}
	link3, err := alr.CreateActivationLink(h.ctx, staffID, "hash-3", time.Hour)
	if err != nil {
		t.Fatalf("recreate after expiry: %v", err)
	}
	if link3 == link2 {
		t.Fatal("expected new link id after expired link")
	}
}

func TestActivateLinkFlowAndErrors(t *testing.T) {
	h := newHarness(t, liveTTL)
	alr := NewActivationLinkRepository(h.p)

	if _, err := alr.ActivateLink(h.ctx, uuid.New(), "hash", "nobody", "$argon2id$x"); !errors.Is(err, ErrActivationLinkExpiredOrActivated) {
		t.Errorf("missing link err = %v, want ErrActivationLinkExpiredOrActivated", err)
	}

	login := testutil.UniqueLogin("act")
	staffID := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		FirstName: "Activate",
	})

	if _, err := alr.ActivateLink(h.ctx, uuid.New(), "hash", login, "$argon2id$x"); !errors.Is(err, ErrActivationLinkExpiredOrActivated) {
		t.Errorf("no link err = %v, want ErrActivationLinkExpiredOrActivated", err)
	}

	expiredID, err := alr.CreateActivationLink(h.ctx, staffID, "expired-hash", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.p.Exec(
		h.ctx,
		"UPDATE activation_links SET expires_at = created_at + interval '1 microsecond' WHERE id = $1",
		expiredID,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := alr.ActivateLink(h.ctx, expiredID, "expired-hash", login, "$argon2id$x"); !errors.Is(err, ErrActivationLinkExpiredOrActivated) {
		t.Errorf("expired link err = %v, want ErrActivationLinkExpiredOrActivated", err)
	}

	st, err := h.sr.GetStaffByID(h.ctx, staffID)
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != domain.StaffPending {
		t.Errorf("staff status = %q, want pending after failed activation", st.Status)
	}

	activeID, err := alr.CreateActivationLink(h.ctx, staffID, "active-hash", time.Hour)
	if err != nil {
		t.Fatalf("create after expiry: %v", err)
	}

	if _, err := alr.ActivateLink(h.ctx, activeID, "wrong-hash", login, "$argon2id$x"); !errors.Is(err, ErrActivationLinkExpiredOrActivated) {
		t.Errorf("wrong secret err = %v, want ErrActivationLinkExpiredOrActivated", err)
	}
	if _, err := alr.ActivateLink(h.ctx, uuid.New(), "active-hash", login, "$argon2id$x"); !errors.Is(err, ErrActivationLinkExpiredOrActivated) {
		t.Errorf("wrong link id err = %v, want ErrActivationLinkExpiredOrActivated", err)
	}

	gotID, err := alr.ActivateLink(h.ctx, activeID, "active-hash", login, "$argon2id$final")
	if err != nil {
		t.Fatalf("ActivateLink: %v", err)
	}
	if gotID != staffID {
		t.Fatalf("got %v, want %v", gotID, staffID)
	}

	creds, err := h.sr.GetStaffCredentials(h.ctx, login)
	if err != nil {
		t.Fatalf("GetStaffCredentials: %v", err)
	}
	if creds.ID != staffID || creds.PasswordHash != "$argon2id$final" || creds.Role != domain.RoleManager {
		t.Fatalf("unexpected creds after activation: %+v", creds)
	}

	link, err := alr.GetStaffActivationLink(h.ctx, activeID, staffID)
	if err != nil {
		t.Fatal(err)
	}
	if link.Status != domain.ActivationLinkActivated || !link.ActivatedAt.Valid {
		t.Fatalf("unexpected activated link: %+v", link)
	}

	if _, err := alr.ActivateLink(h.ctx, activeID, "active-hash", login, "$argon2id$again"); !errors.Is(err, ErrActivationLinkExpiredOrActivated) {
		t.Errorf("reactivate err = %v, want ErrActivationLinkExpiredOrActivated", err)
	}
	if _, err := alr.CreateActivationLink(h.ctx, staffID, "after-act", time.Hour); !errors.Is(err, ErrStaffNotPendingOrNotFound) {
		t.Errorf("create for activated staff err = %v, want ErrStaffNotPendingOrNotFound", err)
	}

	otherStaffID := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{
		FirstName: "Dup",
	})
	otherLinkID, err := alr.CreateActivationLink(h.ctx, otherStaffID, "other-hash", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	var pgErr *pgconn.PgError
	if _, err := alr.ActivateLink(h.ctx, otherLinkID, "other-hash", login, "$argon2id$dup"); !errors.As(err, &pgErr) || pgErr.ConstraintName != "uq_staff_login" {
		t.Errorf("dup login err = %v, want uq_staff_login", err)
	}
	otherLink, err := alr.GetStaffActivationLink(h.ctx, otherLinkID, otherStaffID)
	if err != nil {
		t.Fatal(err)
	}
	if otherLink.Status != domain.ActivationLinkPending {
		t.Errorf("link status after dup login = %q, want pending", otherLink.Status)
	}
}

func TestRevokeExpiredActivationLinks(t *testing.T) {
	h := newHarness(t, liveTTL)
	alr := NewActivationLinkRepository(h.p)

	staffExpired := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{FirstName: "Expired"})
	staffActive := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{FirstName: "Active"})
	staffActivated := createStaffInTx(t, h.ctx, h.sr, domain.StaffCreate{FirstName: "Activated"})

	expiredID, err := alr.CreateActivationLink(h.ctx, staffExpired, "hash-exp", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	activeID, err := alr.CreateActivationLink(h.ctx, staffActive, "hash-act", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	activatedID, err := alr.CreateActivationLink(h.ctx, staffActivated, "hash-done", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := alr.ActivateLink(h.ctx, activatedID, "hash-done", testutil.UniqueLogin("done"), "$argon2id$done"); err != nil {
		t.Fatal(err)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"UPDATE activation_links SET created_at = now() - interval '2 hours', expires_at = now() - interval '1 hour' WHERE id = $1",
		expiredID,
	); err != nil {
		t.Fatal(err)
	}

	affected, err := alr.RevokeExpiredActivationLinks(h.ctx)
	if err != nil {
		t.Fatalf("RevokeExpiredActivationLinks: %v", err)
	}
	if affected != 1 {
		t.Fatalf("affected = %d, want 1", affected)
	}

	gotExpired, err := alr.GetStaffActivationLink(h.ctx, expiredID, staffExpired)
	if err != nil {
		t.Fatal(err)
	}
	if gotExpired.Status != domain.ActivationLinkRevoked || !gotExpired.RevokedAt.Valid {
		t.Errorf("expired link = %+v, want revoked with revoked_at", gotExpired)
	}

	gotActive, err := alr.GetStaffActivationLink(h.ctx, activeID, staffActive)
	if err != nil {
		t.Fatal(err)
	}
	if gotActive.Status != domain.ActivationLinkPending || gotActive.RevokedAt.Valid {
		t.Errorf("active link = %+v, want pending without revoked_at", gotActive)
	}

	gotActivated, err := alr.GetStaffActivationLink(h.ctx, activatedID, staffActivated)
	if err != nil {
		t.Fatal(err)
	}
	if gotActivated.Status != domain.ActivationLinkActivated || gotActivated.RevokedAt.Valid {
		t.Errorf("activated link = %+v, want activated without revoked_at", gotActivated)
	}
}
