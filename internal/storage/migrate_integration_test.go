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
	"hotels", "hotel_contacts", "hotel_room_classes", "hotel_rooms",
	"staff_activities",
	"bookings", "hotel_bookings",
	"refunds",
}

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
	"ck_hotels_name",
	"ck_hotels_country",
	"ck_hotels_city",
	"ck_hotels_address",
	"ck_hotels_status",
	"uq_hotel_contacts_hotel_kind_value",
	"ck_hotel_contacts_kind",
	"ck_hotel_contacts_value",
	"uq_hotel_room_classes_hotel_name",
	"uq_hotel_room_classes_hotel_id",
	"ck_hotel_room_classes_name",
	"uq_hotel_rooms_hotel_name",
	"fk_hotel_rooms_class",
	"ck_hotel_rooms_name",
	"ck_hotel_rooms_max_persons",
	"ck_hotel_rooms_night_price",
	"ck_hotel_rooms_status",
	"ck_staff_activities_action",
	"ck_staff_activities_entity_type",
	"ck_staff_activities_details",
	"ck_staff_activated_login",
	"ck_staff_activated_password_hash",
	"uq_bookings_id_kind",
	"ck_bookings_kind",
	"ck_bookings_status",
	"ck_bookings_total_price",
	"ck_bookings_service_fee",
	"ck_bookings_cancelled",
	"ck_hotel_bookings_kind",
	"fk_hotel_bookings_booking",
	"ck_hotel_bookings_dates",
	"ck_hotel_bookings_guests",
	"ck_hotel_bookings_night_price",
	"ex_hotel_bookings_room_dates",
	"uq_refunds_booking_id",
	"ck_refunds_amount",
}

var expectedIndexes = []string{
	"idx_users_purge_at",
	"idx_top_ups_account_created",
	"idx_sessions_principal_created",
	"idx_sessions_expires_at",
	"idx_activation_links_staff_created",
	"idx_revoked_jtis_expires_at",
	"idx_hotels_country_city",
	"idx_hotels_status",
	"idx_hotel_contacts_hotel_id",
	"idx_hotel_room_classes_hotel_id",
	"idx_hotel_rooms_hotel_id",
	"idx_hotel_rooms_hotel_status",
	"idx_staff_activities_staff_id",
	"idx_staff_activities_entity_id",
	"idx_bookings_user_id",
	"idx_bookings_status",
	"idx_hotel_bookings_room_dates",
	"idx_refunds_account_id",
}

const headVersion int64 = 10

var droppedAfterVersionTwo = []string{"idx_sessions_user_created"}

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

	if err := goose.Up(db, "migrations"); err != nil {
		t.Fatalf("second up: %v", err)
	}
	assertVersion(t, db, headVersion)
	assertTables(t, db, true)
}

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

	sqlUser := insertUser(t, db)
	assertCount(
		t,
		db,
		"SELECT count(*) FROM principals WHERE id = $1",
		sqlUser,
		1,
	)

	if _, err := db.Exec(
		`INSERT INTO sessions (principal_id, token_hash, ip, expires_at)
		 VALUES (uuidv7(), 'tok-stranger', '127.0.0.1', now() + interval '1 hour')`,
	); err == nil {
		t.Error("a session was created for a stranger principal")
	}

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
