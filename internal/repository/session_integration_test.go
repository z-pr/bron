//go:build integration

package repository

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/storage"
	"github.com/z-pr/bron/internal/testutil"
)

const liveTTL = 360 * time.Hour

var shared *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(runSuite(m))
}

func runSuite(m *testing.M) int {
	pool, stop, err := testutil.Container()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer stop() //nolint:errcheck

	if err := storage.Migrate(pool); err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		return 1
	}

	shared = pool

	return m.Run()
}

type harness struct {
	p   *pgxpool.Pool
	r   *UserRepository
	sr  *StaffRepository
	ctx context.Context
}

func newHarness(t *testing.T, ttl time.Duration) harness {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	if err := testutil.ResetTables(ctx, shared); err != nil {
		t.Fatalf("%v", err)
	}

	r := NewUserRepository(shared, ttl)
	sr := NewStaffRepository(shared)

	return harness{p: shared, r: &r, sr: &sr, ctx: ctx}
}

func (h harness) client(t *testing.T) uuid.UUID {
	t.Helper()

	id, err := h.r.CreateUserWithSession(h.ctx, domain.UserCreateDB{
		Email:        testutil.UniqueEmail(),
		Phone:        testutil.UniquePhone(),
		PasswordHash: "$argon2id$v=19$m=1,t=1,p=1$c2FsdA$aGFzaA",
		Name:         "Session Owner",
	}, testutil.UniqueToken("signup"), netip.MustParseAddr("203.0.113.1"))

	if err != nil {
		t.Fatalf("create client: %v", err)
	}

	return id
}

func (h harness) employee(t *testing.T, role domain.Role) uuid.UUID {
	t.Helper()

	c := domain.StaffCreate{
		Login:        testutil.UniqueLogin("emp"),
		FirstName:    "Session",
		PasswordHash: "$argon2id$stub",
	}

	if role == domain.RoleAdmin {
		id, err := h.sr.CreateAdmin(h.ctx, c)
		if err != nil {
			t.Fatalf("create admin: %v", err)
		}

		return id
	}

	tx, err := h.sr.Begin(h.ctx)
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer tx.Rollback(h.ctx)

	id, err := h.sr.CreateStaff(h.ctx, tx, c)
	if err != nil {
		t.Fatalf("create staff: %v", err)
	}

	if err := tx.Commit(h.ctx); err != nil {
		t.Fatalf("commit tx: %v", err)
	}

	return id
}

func (h harness) session(t *testing.T, owner uuid.UUID, ip string) (uuid.UUID, string) {
	t.Helper()

	token := testutil.UniqueToken("sess")

	if err := h.r.CreateSession(h.ctx, owner, token, netip.MustParseAddr(ip)); err != nil {
		t.Fatalf("create session: %v", err)
	}

	var id uuid.UUID
	err := h.p.QueryRow(h.ctx, "SELECT id FROM sessions WHERE token_hash = $1", token).Scan(&id)
	if err != nil {
		t.Fatalf("session row missing after create: %v", err)
	}

	return id, token
}

func (h harness) count(t *testing.T, query string, args ...any) int {
	t.Helper()

	var n int
	if err := h.p.QueryRow(h.ctx, query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}

	return n
}

func (h harness) liveSessions(t *testing.T, owner uuid.UUID) int {
	t.Helper()

	return h.count(t,
		"SELECT count(*) FROM sessions WHERE principal_id = $1 AND expires_at > now()", owner)
}

func TestSessionStoresTheClientAddressForBothFamilies(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	for _, addr := range []string{"203.0.113.42", "2001:db8::1"} {
		id, token := h.session(t, owner, addr)

		var stored string
		err := h.p.QueryRow(h.ctx, "SELECT host(ip) FROM sessions WHERE id = $1", id).Scan(&stored)
		if err != nil {
			t.Fatal(err)
		}
		if stored != addr {
			t.Errorf("stored ip = %q, want %q (token %s)", stored, addr, token)
		}

		got, err := h.r.GetSessionSafe(h.ctx, id, owner)
		if err != nil {
			t.Fatal(err)
		}
		if got.IP != netip.MustParseAddr(addr) {
			t.Errorf("read ip = %v, want %v", got.IP, addr)
		}
		if got.PrincipalID != owner {
			t.Errorf("owner = %v, want %v", got.PrincipalID, owner)
		}
	}
}

func TestSessionCannotBeCreatedForAnAbsentOwner(t *testing.T) {
	h := newHarness(t, liveTTL)

	err := h.r.CreateSession(h.ctx, uuid.New(), testutil.UniqueToken("ghost"), netip.MustParseAddr("203.0.113.9"))

	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		t.Fatalf("got %v, want a foreign key violation", err)
	}
	if pe.Code != "23503" {
		t.Errorf("SQLSTATE = %q, want 23503", pe.Code)
	}
	if pe.ConstraintName != "fk_sessions_principal" {
		t.Errorf("constraint = %q, want fk_sessions_principal", pe.ConstraintName)
	}
}

func TestSessionTokenHashStaysUnique(t *testing.T) {
	h := newHarness(t, liveTTL)

	first := h.client(t)
	second := h.client(t)

	_, token := h.session(t, first, "203.0.113.10")

	err := h.r.CreateSession(h.ctx, second, token, netip.MustParseAddr("203.0.113.11"))

	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		t.Fatalf("duplicate token accepted: %v", err)
	}
	if pe.Code != "23505" || pe.ConstraintName != "uq_sessions_token_hash" {
		t.Errorf("got %s/%s, want 23505/uq_sessions_token_hash", pe.Code, pe.ConstraintName)
	}
}

func TestRevokedSessionStopsWorkingWithoutBreakingTheTTLLimit(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	id, token := h.session(t, owner, "203.0.113.12")

	if err := h.r.RevokeSessionByTokenHash(h.ctx, owner, token); err != nil {
		t.Fatalf("revoke: %v", err)
	}

	var expired, ttlKept bool
	err := h.p.QueryRow(h.ctx, `
		SELECT expires_at <= now(), expires_at > created_at
		FROM sessions WHERE id = $1`, id).Scan(&expired, &ttlKept)
	if err != nil {
		t.Fatal(err)
	}

	if !expired {
		t.Error("revoked session is still usable")
	}
	if !ttlKept {
		t.Error("revocation produced expires_at <= created_at, which the CHECK forbids")
	}

	if _, _, err := h.r.RefreshSession(h.ctx, token, testutil.UniqueToken("after")); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("refresh after revoke = %v, want ErrSessionNotFound", err)
	}
}

func TestRevokeReportsSessionNotFoundRatherThanUser(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)
	_, token := h.session(t, owner, "203.0.113.13")

	if err := h.r.RevokeSessionByTokenHash(h.ctx, owner, token); err != nil {
		t.Fatal(err)
	}

	err := h.r.RevokeSessionByTokenHash(h.ctx, owner, token)
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("second revoke = %v, want ErrSessionNotFound", err)
	}
	if err.Error() != "session not found" {
		t.Errorf("error text = %q, want the bare sentinel", err.Error())
	}
	if errors.Is(err, pgx.ErrNoRows) {
		t.Error("driver error leaked through the repository boundary")
	}
}

func TestRevokeOnlyTouchesTheRequestingOwnersSession(t *testing.T) {
	h := newHarness(t, liveTTL)

	alice := h.client(t)
	bob := h.client(t)

	bobID, bobToken := h.session(t, bob, "203.0.113.14")

	before := h.liveSessions(t, bob)
	if before < 2 {
		t.Fatalf("setup: want bob to hold a signup session plus a second one, got %d", before)
	}

	if err := h.r.RevokeSessionByTokenHash(h.ctx, alice, bobToken); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("cross-owner revoke = %v, want ErrSessionNotFound", err)
	}
	if err := h.r.RevokeSession(h.ctx, bobID, alice); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("cross-owner revoke by id = %v, want ErrSessionNotFound", err)
	}
	if got := h.liveSessions(t, bob); got != before {
		t.Errorf("another owner's revoke left %d live sessions, want the %d untouched", got, before)
	}

	if err := h.r.RevokeSession(h.ctx, bobID, bob); err != nil {
		t.Fatalf("owner revoke by id: %v", err)
	}
	if got := h.liveSessions(t, bob); got != before-1 {
		t.Errorf("after the owner revoked one session, live = %d, want %d", got, before-1)
	}
}

func TestSessionByIDIsScopedToItsOwner(t *testing.T) {
	h := newHarness(t, liveTTL)
	alice := h.client(t)
	bob := h.client(t)

	bobID, _ := h.session(t, bob, "203.0.113.22")

	if _, err := h.r.GetSessionSafe(h.ctx, bobID, alice); !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("cross-principal read = %v, want ErrSessionNotFound", err)
	}

	got, err := h.r.GetSessionSafe(h.ctx, bobID, bob)
	if err != nil {
		t.Fatalf("owner read: %v", err)
	}
	if got.ID != bobID {
		t.Errorf("owner read id = %v, want %v", got.ID, bobID)
	}
}

func TestRefreshRotatesTheTokenAndRefusesTheOldOne(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	oldToken := testutil.UniqueToken("rotate-me")
	if err := h.r.CreateSession(h.ctx, owner, oldToken, netip.MustParseAddr("203.0.113.15")); err != nil {
		t.Fatal(err)
	}

	rotated := testutil.UniqueToken("rotated")

	id, role, err := h.r.RefreshSession(h.ctx, oldToken, rotated)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if id != owner {
		t.Errorf("owner = %v, want %v", id, owner)
	}
	if role != domain.RoleUser {
		t.Errorf("role = %q, want %q", role, domain.RoleUser)
	}

	if _, _, err := h.r.RefreshSession(h.ctx, oldToken, testutil.UniqueToken("replay")); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("replayed token = %v, want ErrSessionNotFound", err)
	}

	id, _, err = h.r.RefreshSession(h.ctx, rotated, testutil.UniqueToken("second"))
	if err != nil {
		t.Fatalf("rotated token rejected: %v", err)
	}
	if id != owner {
		t.Errorf("second refresh owner = %v, want %v", id, owner)
	}
}

func TestRefreshResolvesTheRoleFromTheOwningTable(t *testing.T) {
	h := newHarness(t, liveTTL)

	for _, role := range []domain.Role{domain.RoleAdmin, domain.RoleManager} {
		employee := h.employee(t, role)

		oldToken := testutil.UniqueToken("emp")
		if err := h.r.CreateSession(h.ctx, employee, oldToken, netip.MustParseAddr("198.51.100.7")); err != nil {
			t.Fatalf("%s session: %v", role, err)
		}

		id, got, err := h.r.RefreshSession(h.ctx, oldToken, testutil.UniqueToken("emp-next"))
		if err != nil {
			t.Fatalf("%s refresh: %v", role, err)
		}
		if id != employee {
			t.Errorf("owner = %v, want %v", id, employee)
		}
		if got != role {
			t.Errorf("role = %q, want %q", got, role)
		}
	}
}

func TestSessionListingIsOrderedAndPagesWithoutGaps(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	for range 3 {
		h.session(t, owner, "203.0.113.17")
	}

	all, err := h.r.GetUserSessionsPurge(h.ctx, owner, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 4 {
		t.Fatalf("listed %d sessions, want 4", len(all))
	}

	for i := 1; i < len(all); i++ {
		if !all[i-1].CreatedAt.After(all[i].CreatedAt) {
			t.Fatalf("not newest first at %d: %v then %v", i, all[i-1].CreatedAt, all[i].CreatedAt)
		}
	}

	page, err := h.r.GetUserSessionsPurge(h.ctx, owner, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 {
		t.Fatalf("page has %d rows, want 2", len(page))
	}
	if page[0].ID != all[1].ID || page[1].ID != all[2].ID {
		t.Error("offset page does not continue where the first page stopped")
	}
}

func TestSessionListingHidesASoftDeletedClientButKeepsTheRows(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)
	h.session(t, owner, "203.0.113.19")

	if err := h.r.DeleteUserPurge(h.ctx, owner); err != nil {
		t.Fatalf("soft delete: %v", err)
	}

	list, err := h.r.GetUserSessionsPurge(h.ctx, owner, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("a deleted client still lists %d sessions", len(list))
	}
	if h.liveSessions(t, owner) != 2 {
		t.Error("soft delete must not remove session rows; the grace window still needs them")
	}
}

func TestSessionListingIsScopedToClientsNotEmployees(t *testing.T) {
	h := newHarness(t, liveTTL)
	employee := h.employee(t, domain.RoleAdmin)

	h.session(t, employee, "198.51.100.8")

	list, err := h.r.GetUserSessionsPurge(h.ctx, employee, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("client listing returned %d employee sessions", len(list))
	}
}

func TestUnknownSessionIDReportsNotFound(t *testing.T) {
	h := newHarness(t, liveTTL)

	_, err := h.r.GetSessionSafe(h.ctx, uuid.New(), uuid.New())
	if !errors.Is(err, ErrSessionNotFound) {
		t.Fatalf("got %v, want ErrSessionNotFound", err)
	}
	if err.Error() != "session not found" {
		t.Errorf("error text = %q, want the bare sentinel", err.Error())
	}
}

func TestSignupWritesOwnerAccountAndSessionTogether(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	if n := h.count(t, "SELECT count(*) FROM users WHERE id = $1", owner); n != 1 {
		t.Errorf("users rows = %d, want 1", n)
	}
	if n := h.count(t, "SELECT count(*) FROM accounts WHERE user_id = $1", owner); n != 1 {
		t.Errorf("accounts rows = %d, want exactly one per client", n)
	}
	if n := h.count(t, "SELECT count(*) FROM principals WHERE id = $1 AND kind = 'user'", owner); n != 1 {
		t.Errorf("principals rows = %d, want the mirror to exist before the session", n)
	}
	if h.liveSessions(t, owner) != 1 {
		t.Error("signup must open exactly one session")
	}
}

func TestPasswordChangeInvalidatesEveryLiveSession(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	h.session(t, owner, "203.0.113.20")
	lastID, lastToken := h.session(t, owner, "203.0.113.21")

	if h.liveSessions(t, owner) != 3 {
		t.Fatalf("setup: want 3 live sessions")
	}

	err := h.r.UpdatePasswordAndRevokeSessions(h.ctx, owner, "$argon2id$v=19$m=1,t=1,p=1$bmV3$mQ")
	if err != nil {
		t.Fatalf("password change: %v", err)
	}

	if h.liveSessions(t, owner) != 0 {
		t.Errorf("%d sessions survived a password change", h.liveSessions(t, owner))
	}
	if n := h.count(t,
		"SELECT count(*) FROM sessions WHERE principal_id = $1 AND expires_at <= created_at", owner); n != 0 {
		t.Errorf("%d sessions violate ck_sessions_ttl after revocation", n)
	}

	if _, _, err := h.r.RefreshSession(h.ctx, lastToken, testutil.UniqueToken("stolen")); !errors.Is(err, ErrSessionNotFound) {
		t.Errorf("a token issued before the change still works: %v", err)
	}

	safe, err := h.r.GetSessionSafe(h.ctx, lastID, owner)
	if err != nil {
		t.Fatal(err)
	}
	if !safe.ExpiresAt.Equal(safe.CreatedAt.Add(time.Microsecond)) {
		t.Errorf("session %v expires at %v, want %v", safe.ID, safe.ExpiresAt, safe.CreatedAt.Add(time.Microsecond))
	}

	if err := h.r.UpdatePasswordAndRevokeSessions(h.ctx, owner, "$argon2id$v=19$m=1,t=1,p=1$YWdhaW4$bQ"); err != nil {
		t.Errorf("changing the password with no live sessions failed: %v", err)
	}
}

func TestPasswordChangeReportsADeletedClient(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	if err := h.r.DeleteUserPurge(h.ctx, owner); err != nil {
		t.Fatal(err)
	}

	err := h.r.UpdatePasswordAndRevokeSessions(h.ctx, owner, "$argon2id$v=19$m=1,t=1,p=1$aA$bB")
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("got %v, want ErrUserNotFound", err)
	}
	if err.Error() != "user not found" {
		t.Errorf("error text = %q, want the bare sentinel", err.Error())
	}
}

func TestDeleteExpiredSessions(t *testing.T) {
	h := newHarness(t, liveTTL)
	owner := h.client(t)

	recentTok := testutil.UniqueToken("recent-expired")
	if err := h.r.CreateSession(h.ctx, owner, recentTok, netip.MustParseAddr("192.0.2.1")); err != nil {
		t.Fatal(err)
	}

	oldTok := testutil.UniqueToken("old-expired")
	if err := h.r.CreateSession(h.ctx, owner, oldTok, netip.MustParseAddr("192.0.2.2")); err != nil {
		t.Fatal(err)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"UPDATE sessions SET created_at = now() - interval '2 days', expires_at = now() - interval '1 day' WHERE token_hash = $1",
		recentTok,
	); err != nil {
		t.Fatal(err)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"UPDATE sessions SET created_at = now() - interval '12 days', expires_at = now() - interval '11 days' WHERE token_hash = $1",
		oldTok,
	); err != nil {
		t.Fatal(err)
	}

	affected, err := h.r.DeleteExpiredSessions(h.ctx, 10*24*time.Hour)
	if err != nil {
		t.Fatalf("DeleteExpiredSessions: %v", err)
	}
	if affected != 1 {
		t.Fatalf("affected = %d, want 1", affected)
	}

	remaining, err := h.r.GetUserSessionsPurge(h.ctx, owner, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 2 {
		t.Fatalf("remaining sessions = %d, want 2", len(remaining))
	}
}
