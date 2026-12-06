package handler

import (
	"errors"
	"strings"
	"testing"
	"uuid"
)

func TestValidEmail(t *testing.T) {
	for _, tc := range []struct {
		in      string
		want    string
		wantErr bool
	}{
		{in: "Pavel@Example.COM", want: "pavel@example.com"},
		{in: "  a@b.co  ", want: "a@b.co"},
		{in: "ivan.oconnor+tag@sub.example.co.uk", want: "ivan.oconnor+tag@sub.example.co.uk"},
		{in: "", wantErr: true},
		{in: "   ", wantErr: true},
		{in: "not-an-email", wantErr: true},
		{in: "@example.com", wantErr: true},
		{in: "a@", wantErr: true},
		{in: "a@@b.com", wantErr: true},
		{in: "a@b", wantErr: true}, // no dot in the domain
		{in: "a@.b.com", wantErr: true},
		{in: "a@b..com", wantErr: true},
		{in: "a@b.com.", wantErr: true},
		{in: "Иван <a@b.co>", wantErr: true}, // mail.ParseAddress accepts this
		{in: "a b@c.com", wantErr: true},
	} {
		got, fe := validEmail("email", tc.in)

		if tc.wantErr {
			if fe == nil {
				t.Errorf("validEmail(%q) accepted, want rejection", tc.in)
			}
			continue
		}
		if fe != nil {
			t.Errorf("validEmail(%q) rejected: %s", tc.in, fe.Message)
			continue
		}
		if got != tc.want {
			t.Errorf("validEmail(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidEmailTooLong(t *testing.T) {
	long := make([]byte, 0, emailMax+8)
	for range emailMax + 2 {
		long = append(long, 'a')
	}
	long = append(long, '@', 'b', '.', 'c', 'o')

	if _, fe := validEmail("email", string(long)); fe == nil {
		t.Fatal("want rejection for an over-long address")
	} else if fe.Code != "too_long" {
		t.Fatalf("want too_long, got %q", fe.Code)
	}
}

// The old canonicalizer left "+" in place, so the standard Russian format was
// rejected as "10 chars long".
func TestValidPhoneNormalises(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{in: "9161234567", want: "9161234567"},
		{in: "+7 (916) 123-45-67", want: "9161234567"},
		{in: "89161234567", want: "9161234567"},
		{in: "7-916-123-45-67", want: "9161234567"},
		{in: " 916 123 45 67 ", want: "9161234567"},
	} {
		got, fe := validPhone("phone_number", tc.in)
		if fe != nil {
			t.Errorf("validPhone(%q) rejected: %s", tc.in, fe.Message)
			continue
		}
		if got != tc.want {
			t.Errorf("validPhone(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidPhoneRejects(t *testing.T) {
	for _, tc := range []struct {
		in      string
		wantErr string
	}{
		{in: "123", wantErr: "invalid_format"},
		{in: "", wantErr: "required"},
		{in: "abcdefghij", wantErr: "not_digits"},
		{in: "77712345678901", wantErr: "invalid_format"},
		{in: "+1 916 123 45 67", wantErr: "invalid_format"},
	} {
		_, fe := validPhone("phone_number", tc.in)
		if fe == nil {
			t.Errorf("validPhone(%q) accepted, want %s", tc.in, tc.wantErr)
			continue
		}
		if fe.Code != tc.wantErr {
			t.Errorf(
				"validPhone(%q) code = %q, want %q",
				tc.in,
				fe.Code,
				tc.wantErr,
			)
		}
	}
}

// The name used to be cut at the first space by the service; the handler must
// keep it whole and reject only real problems.
func TestValidName(t *testing.T) {
	got, fe := validName("  Anna   Petrowna ")
	if fe != nil {
		t.Fatalf("rejected: %s", fe.Message)
	}
	if got != "Anna Petrowna" {
		t.Fatalf("got %q, want %q", got, "Anna Petrowna")
	}

	for _, tc := range []struct {
		in      string
		wantErr string
	}{
		{in: "", wantErr: "required"},
		{in: "   ", wantErr: "required"},
		{in: "A", wantErr: "too_short"},
		{in: strings.Repeat("a", nameMax+1), wantErr: "too_long"},
	} {
		if _, fe := validName(tc.in); fe == nil || fe.Code != tc.wantErr {
			t.Errorf("validName(%q) = %v, want %s", tc.in, fe, tc.wantErr)
		}
	}
}

func TestValidPassword(t *testing.T) {
	for _, tc := range []struct {
		in      string
		wantErr string
	}{
		{in: "", wantErr: "required"},
		{in: "x", wantErr: "too_short"},
		{in: "abcdefgh", wantErr: ""},
		{in: strings.Repeat("a", passwordMax), wantErr: ""}, // exactly passwordMax
		{in: strings.Repeat("a", passwordMax+1), wantErr: "too_long"},
	} {
		fe := validPassword("password", tc.in)
		if tc.wantErr == "" {
			if fe != nil {
				t.Errorf("validPassword(%q) rejected: %s", tc.in, fe.Message)
			}
			continue
		}
		if fe == nil || fe.Code != tc.wantErr {
			t.Errorf("validPassword(%q) = %v, want %s", tc.in, fe, tc.wantErr)
		}
	}
}

// limit used to make offset mandatory and turned both bad values into a 500.
func TestParsePage(t *testing.T) {
	for _, tc := range []struct {
		query      map[string][]string
		name       string
		wantOffset uint64
		wantLimit  uint64
		wantFields int
	}{
		{name: "defaults", wantOffset: 0, wantLimit: defaultPage},
		{name: "limit alone", query: q("limit", "5"), wantOffset: 0, wantLimit: 5},
		{name: "offset alone", query: q("offset", "30"), wantOffset: 30, wantLimit: defaultPage},
		{name: "both", query: q("limit", "5", "offset", "10"), wantOffset: 10, wantLimit: 5},
		{name: "huge limit clamps", query: q("limit", "100000000"), wantLimit: maxPageLimit},
		{name: "max uint limit clamps", query: q("limit", "18446744073709551615"), wantLimit: maxPageLimit},
		{name: "bad limit", query: q("limit", "abc"), wantFields: 1},
		{name: "zero limit", query: q("limit", "0"), wantFields: 1},
		{name: "negative limit", query: q("limit", "-5"), wantFields: 1},
		{name: "bad offset", query: q("offset", "x"), wantFields: 1},
		{name: "overflowing offset", query: q("offset", "99999999999999999999"), wantFields: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			off, lim, fields := parsePage(tc.query)

			if tc.wantFields != 0 {
				if len(fields) != tc.wantFields {
					t.Fatalf(
						"got %d field errors, want %d (%v)",
						len(fields),
						tc.wantFields,
						fields,
					)
				}
				return
			}
			if len(fields) != 0 {
				t.Fatalf("unexpected field errors: %v", fields)
			}
			if off != tc.wantOffset || lim != tc.wantLimit {
				t.Fatalf("got offset=%d limit=%d, want offset=%d limit=%d",
					off, lim, tc.wantOffset, tc.wantLimit)
			}
		})
	}
}

func q(kv ...string) map[string][]string {
	m := map[string][]string{}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = []string{kv[i+1]}
	}
	return m
}

func TestParseID(t *testing.T) {
	if _, err := parseID("garbage"); !errors.Is(err, ErrInvalidUUIDFormat) {
		t.Fatalf("got %v", err)
	}
	id := uuid.MustParse("01a23d75-d9bf-71b2-b933-1b35c5a9b642")
	if got, err := parseID(id.String()); err != nil || got != id {
		t.Fatalf("got %v, %v", got, err)
	}
}
