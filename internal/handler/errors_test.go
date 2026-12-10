package handler

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/repository"
	"github.com/z-pr/bron/internal/service"
	"github.com/z-pr/bron/pkg/validate"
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
			name:       "room already booked",
			in:         &pgconn.PgError{Code: "23P01", ConstraintName: "ex_hotel_bookings_room_dates"},
			wantKind:   Conflict,
			wantStatus: http.StatusConflict,
			wantCode:   "room_already_booked",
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

func TestTranslateKeepsExistingAppError(t *testing.T) {
	orig := invalidFields(FieldError{"email", "required", "Укажите почту"})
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
		if strings.HasSuffix(e.Message, ".") {
			t.Errorf("message has trailing dot: %q (from %v)", e.Message, in)
		}
		for _, leak := range []string{"SQLSTATE", "ERROR:", "no rows", "constraint", "boom", "pq:", "pgx"} {
			if strings.Contains(e.Message, leak) {
				t.Errorf("message leaks internals %q: %q", leak, e.Message)
			}
		}
	}
}

func TestTranslateServiceValidationAndRefreshErrors(t *testing.T) {
	ve := translate(&validate.Error{
		Fields: []validate.FieldError{{Field: "email", Code: validate.CodeRequired}},
	})
	if ve.Kind != Invalid || ve.Code != codeValidationFailed {
		t.Fatalf("got (%v, %q), want (Invalid, %q)", ve.Kind, ve.Code, codeValidationFailed)
	}
	if len(ve.Fields) != 1 || ve.Fields[0].Message == "" {
		t.Fatalf("fields = %+v, want 1 field with Russian message", ve.Fields)
	}

	rt := translate(service.ErrInvalidRefreshToken)
	if rt.Kind != Unauthenticated || rt.Code != "invalid_refresh_token" {
		t.Fatalf("got (%v, %q), want (Unauthenticated, invalid_refresh_token)", rt.Kind, rt.Code)
	}
}
