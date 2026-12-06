//go:build integration

package storage

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/z-pr/bron/internal/testutil"
)

var expectedTables = []string{
	"users", "accounts", "top_ups", "sessions", "principals", "staff",
	"activation_links", "revoked_jtis",
}

// Constraints and indexes whose names the handler relies on: translatePg maps
// SQLSTATE plus the constraint name onto a per-field answer, so a rename here
// silently degrades every client-facing error message.
var expectedConstraints = []string{
	"uq_users_email",
	"uq_users_phone_number",
	"ck_users_email_format",
	"ck_users_phone_digits",
	"ck_users_first_name",
	"ck_users_purge_after_created",
	"uq_accounts_user_id",
	"ck_accounts_balance",
	"uq_sessions_token_hash",
	"ck_sessions_ttl",
	"fk_sessions_principal",
	"ck_principals_kind",
	"uq_staff_login",
	"ck_staff_role",
	"ck_staff_login",
	"ck_staff_status",
	"ck_activation_links_status",
	"ck_activation_links_ttl",
	"ck_activation_links_activated",
	"uq_revoked_jtis_jti",
	"ck_revoked_jtis_ttl",
	"ck_activation_links_secret_hash",
}

var expectedIndexes = []string{
	"idx_users_purge_at",
	"idx_top_ups_account_created",
	"idx_sessions_principal_created",
	"idx_sessions_expires_at",
	"idx_activation_links_staff_created",
	"idx_revoked_jtis_expires_at",
}

// headVersion is the numeric part of the newest migration file.
const headVersion int64 = 4

// droppedAfterVersionTwo is the 00001 index that 00002 replaces when it re-pins
// sessions onto principals. Left behind, it would be a second index paying for
// writes and serving nothing.
var droppedAfterVersionTwo = []string{"idx_sessions_user_created"}

// TestMigrationRoundTrip runs up -> reset -> up on a throwaway container.
//
// The first up proves the schema builds; the reset proves the Down section can
// actually run (it once failed on a dollar-quoted function body and on dropping
// a trigger after its table); the second up proves Down left nothing behind
// that would collide, such as the touch_updated_at function.
func TestMigrationRoundTrip(t *testing.T) {
	p := testutil.ContainerDB(t)
	db := stdlib.OpenDBFromPool(p)

	goose.SetBaseFS(migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect(string(goose.DialectPostgres)); err != nil {
		t.Fatalf("set dialect: %v", err)
	}

	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatalf("up: %v", err)
	}
	assertVersion(t, db, headVersion)
	assertTables(t, db, true)
	assertSchemaDetails(t, db)

	if err := goose.Reset(db, "migrations"); err != nil {
		t.Fatalf("reset: %v", err)
	}
	assertVersion(t, db, 0)
	assertTables(t, db, false)

	// The function lives outside the tables, so a Down that forgets to drop it
	// makes this second up fail with "function already exists".
	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatalf("second up: %v", err)
	}
	assertVersion(t, db, headVersion)
	assertTables(t, db, true)
}

// TestSchemaGuards covers the invariants the application relies on but cannot
// enforce from Go alone.
func TestSchemaGuards(t *testing.T) {
	p := testutil.ContainerDB(t)
	db := stdlib.OpenDBFromPool(p)

	goose.SetBaseFS(migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect(string(goose.DialectPostgres)); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatal(err)
	}

	t.Run("sessions.ip is INET NOT NULL", func(t *testing.T) {
		var dataType, nullable string
		err := db.QueryRow(`
			SELECT data_type, is_nullable FROM information_schema.columns
			WHERE table_schema = 'public' AND table_name = 'sessions' AND column_name = 'ip'`,
		).Scan(&dataType, &nullable)
		if err != nil {
			t.Fatal(err)
		}
		if dataType != "inet" {
			t.Errorf("ip type = %q, want inet", dataType)
		}
		if nullable != "NO" {
			t.Errorf("ip nullable = %q, want NO", nullable)
		}
	})

	t.Run("updated_at trigger exists", func(t *testing.T) {
		var n int
		err := db.QueryRow(`
			SELECT count(*) FROM pg_trigger
			WHERE tgname = 'trg_users_updated_at' AND NOT tgisinternal`).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("trg_users_updated_at count = %d, want 1", n)
		}
	})

	t.Run("users partial index is partial", func(t *testing.T) {
		var indexDef string
		err := db.QueryRow(`
			SELECT indexdef FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'idx_users_purge_at'`).Scan(&indexDef)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(indexDef, "purge_at IS NULL") {
			t.Errorf("index is not partial: %q", indexDef)
		}
	})

	t.Run("redundant single-column top_ups index is gone", func(t *testing.T) {
		var n int
		err := db.QueryRow(`
			SELECT count(*) FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = 'idx_top_ups_account_id'`).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Error(
				"idx_top_ups_account_id still exists; the composite index supersedes it",
			)
		}
	})
}

func assertVersion(t *testing.T, db *sql.DB, want int64) {
	t.Helper()

	got, err := goose.GetDBVersion(db)
	if err != nil {
		t.Fatalf("get version: %v", err)
	}
	if got != want {
		t.Errorf("goose version = %d, want %d", got, want)
	}
}

func assertTables(t *testing.T, db *sql.DB, wantPresent bool) {
	t.Helper()

	for _, table := range expectedTables {
		var n int
		err := db.QueryRow(`
			SELECT count(*) FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = $1`, table).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if (n == 1) != wantPresent {
			t.Errorf(
				"table %s present = %v, want %v",
				table,
				n == 1,
				wantPresent,
			)
		}
	}
}

func assertSchemaDetails(t *testing.T, db *sql.DB) {
	t.Helper()

	for _, name := range expectedConstraints {
		var n int
		err := db.QueryRow(`SELECT count(*) FROM pg_constraint WHERE conname = $1`, name).
			Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("constraint %s count = %d, want 1", name, n)
		}
	}

	for _, name := range expectedIndexes {
		var n int
		err := db.QueryRow(`
			SELECT count(*) FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = $1`, name).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 1 {
			t.Errorf("index %s count = %d, want 1", name, n)
		}
	}

	for _, name := range droppedAfterVersionTwo {
		var n int
		err := db.QueryRow(`
			SELECT count(*) FROM pg_indexes
			WHERE schemaname = 'public' AND indexname = $1`, name).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("index %s survived the migration that replaces it", name)
		}
	}
}

// The mirror is the whole reason sessions can have one owner column, so the
// trigger is load-bearing and asserted here rather than only in Go.
func TestPrincipalsMirroring(t *testing.T) {
	p := testutil.ContainerDB(t)
	db := stdlib.OpenDBFromPool(p)

	goose.SetBaseFS(migrations)
	goose.SetLogger(goose.NopLogger())
	if err := goose.SetDialect(string(goose.DialectPostgres)); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatal(err)
	}

	userID := insertUser(t, db)
	staffID := insertStaff(t, db, testutil.UniqueLogin("mirror"))

	for _, tc := range []struct {
		name     string
		id       string
		wantKind string
	}{
		{name: "user", id: userID, wantKind: "user"},
		{name: "staff", id: staffID, wantKind: "staff"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var kind string
			err := db.QueryRow("SELECT kind FROM principals WHERE id = $1", tc.id).
				Scan(&kind)
			if err != nil {
				t.Fatalf("no principals row: %v", err)
			}
			if kind != tc.wantKind {
				t.Errorf("kind = %q, want %q", kind, tc.wantKind)
			}
		})
	}

	// A hard delete of the owner must take the principal with it, which is what
	// then cascades the sessions.
	if _, err := db.Exec(
		"DELETE FROM users WHERE id = $1",
		userID,
	); err != nil {
		t.Fatal(err)
	}
	assertCount(
		t,
		db,
		"SELECT count(*) FROM principals WHERE id = $1",
		userID,
		0,
	)

	// The trigger is on the table, not on the application, so a row written by
	// hand is mirrored the same way. That is what makes a psql INSERT or a future
	// data import safe.
	sqlUser := insertUser(t, db)
	assertCount(
		t,
		db,
		"SELECT count(*) FROM principals WHERE id = $1",
		sqlUser,
		1,
	)

	// An id in neither table cannot own a session.
	if _, err := db.Exec(
		`INSERT INTO sessions (principal_id, token_hash, ip, expires_at)
		 VALUES (uuidv7(), 'tok-stranger', '127.0.0.1', now() + interval '1 hour')`,
	); err == nil {
		t.Error("a session was created for a stranger principal")
	}

	// kind cannot be anything else.
	if _, err := db.Exec(
		"INSERT INTO principals (id, kind) VALUES (uuidv7(), 'robot')",
	); err == nil {
		t.Error("principals.kind accepted an unknown value")
	}
}

func assertCount(t *testing.T, db *sql.DB, query, arg string, want int) {
	t.Helper()

	var got int
	if err := db.QueryRow(query, arg).Scan(&got); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if got != want {
		t.Errorf("%s for %s = %d, want %d", query, arg, got, want)
	}
}

func insertUser(t *testing.T, db *sql.DB) string {
	t.Helper()

	var id string
	err := db.QueryRow(
		`INSERT INTO users (email, phone_number, password_hash, first_name)
		 VALUES ($1, $2, 'h', 'Migrated') RETURNING id`,
		testutil.UniqueEmail(), testutil.UniquePhone(),
	).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	return id
}

func insertStaff(t *testing.T, db *sql.DB, login string) string {
	t.Helper()

	var id string
	err := db.QueryRow(
		"INSERT INTO staff (login, first_name, password_hash, role) VALUES ($1, 'Admin', 'h', 'admin') RETURNING id",
		login,
	).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}

	return id
}
