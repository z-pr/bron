package handler

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/repository"
	"github.com/z-pr/bron/internal/service"
)

func TestTranslate(t *testing.T) {
	for _, tc := range []struct {
		name       string
		in         error
		wantKind   Kind
		wantStatus int
		wantCode   string
	}{
		{
			name:       "missing account outside login is a 404",
			in:         repository.ErrUserNotFound,
			wantKind:   NotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "account_not_found",
		},
		{
			name:       "bad password",
			in:         service.ErrInvalidCredentials,
			wantKind:   Unauthenticated,
			wantStatus: http.StatusUnauthorized,
			wantCode:   "invalid_credentials",
		},
		{
			name:       "missing session",
			in:         repository.ErrSessionNotFound,
			wantKind:   NotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "session_not_found",
		},
		{
			name:       "email taken",
			in:         &pgconn.PgError{Code: "23505", ConstraintName: "uq_users_email"},
			wantKind:   Conflict,
			wantStatus: http.StatusConflict,
			wantCode:   "email_taken",
		},
		{
			name:       "phone taken",
			in:         &pgconn.PgError{Code: "23505", ConstraintName: "uq_users_phone_number"},
			wantKind:   Conflict,
			wantStatus: http.StatusConflict,
			wantCode:   "phone_taken",
		},
		{
			name:       "missing employee behind a foreign key",
			in:         &pgconn.PgError{Code: "23503"},
			wantKind:   NotFound,
			wantStatus: http.StatusNotFound,
			wantCode:   "not_found",
		},
		{
			name:       "value too long",
			in:         &pgconn.PgError{Code: "22001", ColumnName: "first_name"},
			wantKind:   Invalid,
			wantStatus: http.StatusBadRequest,
			wantCode:   "validation_failed",
		},
		{
			name:       "malformed token subject is our bug",
			in:         ErrInvalidUUIDFormat,
			wantKind:   Internal,
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal",
		},
		{
			name:       "driver failure stays internal",
			in:         errors.New("dial tcp 127.0.0.1:5432: connect: connection refused"),
			wantKind:   Internal,
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal",
		},
		{
			name:       "nil-safe path for an unwrapped pg error",
			in:         &pgconn.PgError{Code: "57P01"},
			wantKind:   Internal,
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := translate(tc.in)

			if got.Kind != tc.wantKind {
				t.Errorf("kind = %v, want %v", got.Kind, tc.wantKind)
			}
			if got.Kind.status() != tc.wantStatus {
				t.Errorf("status = %d, want %d", got.Kind.status(), tc.wantStatus)
			}
			if got.Code != tc.wantCode {
				t.Errorf("code = %q, want %q", got.Code, tc.wantCode)
			}
			if got.Message == "" {
				t.Error("empty user message")
			}
		})
	}
}

// An already-annotated error must survive untouched, so validation performed in
// the handler is not re-mapped into a generic message.
func TestTranslateKeepsExistingAppError(t *testing.T) {
	orig := invalidFields(FieldError{"email", "required", "Укажите почту."})
	got := translate(wrapDeep(orig))

	if got != orig {
		t.Fatalf("translate rewrote an apperror: %+v", got)
	}
	if len(got.Fields) != 1 || got.Fields[0].Field != "email" {
		t.Fatalf("fields lost: %+v", got.Fields)
	}
}

func wrapDeep(err error) error {
	return errors.Join(errors.New("context: while registering"), err)
}

// The client-facing text is Russian and never the driver's words.
func TestMessagesAreRussianAndClean(t *testing.T) {
	inputs := []error{
		repository.ErrUserNotFound,
		repository.ErrSessionNotFound,
		service.ErrInvalidCredentials,
		ErrInvalidUUIDFormat,
		&pgconn.PgError{Code: "23505", ConstraintName: "uq_users_email"},
		&pgconn.PgError{Code: "22001", ColumnName: "email"},
		errors.New("boom: could not connect to server"),
	}

	for _, in := range inputs {
		e := translate(in)

		if !strings.ContainsAny(e.Message, "абвгдежзийклмнопрстуфхцчшщъыьэюя") {
			t.Errorf("message is not Russian: %q (from %v)", e.Message, in)
		}
		for _, leak := range []string{"SQLSTATE", "ERROR:", "no rows", "constraint", "boom", "pq:", "pgx"} {
			if strings.Contains(e.Message, leak) {
				t.Errorf("message leaks internals %q: %q", leak, e.Message)
			}
		}
	}
}

// Sign-in must not reveal whether an account exists: both branches have to
// produce the same kind, code and message.
func TestMaskLoginFailureIsIndistinguishable(t *testing.T) {
	unknown := translate(maskLoginFailure(repository.ErrUserNotFound))
	wrongPassword := translate(maskLoginFailure(service.ErrInvalidCredentials))

	if unknown.Kind != wrongPassword.Kind ||
		unknown.Code != wrongPassword.Code ||
		unknown.Message != wrongPassword.Message {
		t.Fatalf("login branches differ: %+v vs %+v", unknown, wrongPassword)
	}
	if unknown.Kind != Unauthenticated {
		t.Fatalf("kind = %v, want Unauthenticated", unknown.Kind)
	}

	// A malformed request stays a 400, it is not masked into 401.
	bad := invalidFields(FieldError{"unq", "required", "Укажите почту."})
	if got := maskLoginFailure(bad); !errors.Is(got, bad) {
		t.Fatalf("validation error was masked: %v", got)
	}
	if translate(bad).Kind != Invalid {
		t.Fatal("validation error lost its kind")
	}

	// An infrastructure failure must not be reported as bad credentials.
	down := translate(maskLoginFailure(errors.New("connect: connection refused")))
	if down.Kind != Internal {
		t.Fatalf("kind = %v, want Internal", down.Kind)
	}
}
