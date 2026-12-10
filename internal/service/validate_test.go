package service

import (
	"strings"
	"testing"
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
		{in: "a@b", wantErr: true},
		{in: "a@.b.com", wantErr: true},
		{in: "a@b..com", wantErr: true},
		{in: "a@b.com.", wantErr: true},
		{in: "Иван <a@b.co>", wantErr: true},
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
			t.Errorf("validEmail(%q) rejected: %s", tc.in, fe.Code)
			continue
		}
		if got != tc.want {
			t.Errorf("validEmail(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidEmailTooLong(t *testing.T) {
	long := make([]byte, 0, EmailMax+8)
	for range EmailMax + 2 {
		long = append(long, 'a')
	}
	long = append(long, '@', 'b', '.', 'c', 'o')

	if _, fe := validEmail("email", string(long)); fe == nil {
		t.Fatal("want rejection for an over-long address")
	} else if fe.Code != CodeTooLong {
		t.Fatalf("want too_long, got %q", fe.Code)
	}
}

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
			t.Errorf("validPhone(%q) rejected: %s", tc.in, fe.Code)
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
		{in: "123", wantErr: CodeInvalidFormat},
		{in: "", wantErr: CodeRequired},
		{in: "abcdefghij", wantErr: CodeNotDigits},
		{in: "77712345678901", wantErr: CodeInvalidFormat},
		{in: "+1 916 123 45 67", wantErr: CodeInvalidFormat},
	} {
		_, fe := validPhone("phone_number", tc.in)
		if fe == nil {
			t.Errorf("validPhone(%q) accepted, want %s", tc.in, tc.wantErr)
			continue
		}
		if fe.Code != tc.wantErr {
			t.Errorf("validPhone(%q) code = %q, want %q", tc.in, fe.Code, tc.wantErr)
		}
	}
}

func TestValidName(t *testing.T) {
	got, fe := validNameField("name", "  Anna   Petrowna ")
	if fe != nil {
		t.Fatalf("rejected: %s", fe.Code)
	}
	if got != "Anna Petrowna" {
		t.Fatalf("got %q, want %q", got, "Anna Petrowna")
	}

	for _, tc := range []struct {
		in      string
		wantErr string
	}{
		{in: "", wantErr: CodeRequired},
		{in: "   ", wantErr: CodeRequired},
		{in: "A", wantErr: CodeTooShort},
		{in: strings.Repeat("a", NameMax+1), wantErr: CodeTooLong},
	} {
		if _, fe := validNameField("name", tc.in); fe == nil || fe.Code != tc.wantErr {
			t.Errorf("validNameField(%q) = %v, want %s", tc.in, fe, tc.wantErr)
		}
	}
}

func TestValidPassword(t *testing.T) {
	for _, tc := range []struct {
		in      string
		wantErr string
	}{
		{in: "", wantErr: CodeRequired},
		{in: "x", wantErr: CodeTooShort},
		{in: "abcdefgh", wantErr: ""},
		{in: strings.Repeat("a", PasswordMax), wantErr: ""},
		{in: strings.Repeat("a", PasswordMax+1), wantErr: CodeTooLong},
	} {
		fe := validPassword("password", tc.in)
		if tc.wantErr == "" {
			if fe != nil {
				t.Errorf("validPassword(%q) rejected: %s", tc.in, fe.Code)
			}
			continue
		}
		if fe == nil || fe.Code != tc.wantErr {
			t.Errorf("validPassword(%q) = %v, want %s", tc.in, fe, tc.wantErr)
		}
	}
}

func TestValidLogin(t *testing.T) {
	got, fe := validLogin("  Manager1  ")
	if fe != nil || got != "manager1" {
		t.Fatalf("got (%q, %v), want (%q, nil)", got, fe, "manager1")
	}

	for _, tc := range []struct {
		in      string
		wantErr string
	}{
		{in: "", wantErr: CodeRequired},
		{in: "ab", wantErr: CodeTooShort},
		{in: strings.Repeat("a", LoginMax+1), wantErr: CodeTooLong},
		{in: "mgr_1", wantErr: CodeInvalidFormat},
	} {
		if _, fe := validLogin(tc.in); fe == nil || fe.Code != tc.wantErr {
			t.Errorf("validLogin(%q) = %v, want %s", tc.in, fe, tc.wantErr)
		}
	}
}

func TestNormalizePage(t *testing.T) {
	for _, tc := range []struct {
		name       string
		inOffset   uint64
		inLimit    uint64
		wantOffset uint64
		wantLimit  uint64
		wantCode   string
	}{
		{name: "defaults", wantOffset: 0, wantLimit: DefaultPageLimit},
		{name: "limit clamped", inLimit: 18446744073709551615, wantLimit: MaxPageLimit},
		{name: "valid pair", inOffset: 10, inLimit: 5, wantOffset: 10, wantLimit: 5},
		{name: "offset too large", inOffset: MaxPageOffset + 1, wantCode: CodeTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			off, lim, fe := normalizePage(tc.inOffset, tc.inLimit)
			if tc.wantCode != "" {
				if fe == nil || fe.Code != tc.wantCode {
					t.Fatalf("got %v, want code %s", fe, tc.wantCode)
				}
				return
			}
			if fe != nil {
				t.Fatalf("unexpected error: %v", fe)
			}
			if off != tc.wantOffset || lim != tc.wantLimit {
				t.Fatalf("got (%d, %d), want (%d, %d)", off, lim, tc.wantOffset, tc.wantLimit)
			}
		})
	}
}

func TestValidHotelPhone(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{in: "+7 (916) 123-45-67", want: "+79161234567"},
		{in: "+44 20 7946 0958", want: "+442079460958"},
		{in: "1234567", want: "1234567"},
		{in: "123456789012345", want: "123456789012345"},
	} {
		got, fe := validHotelPhone("value", tc.in)
		if fe != nil || got != tc.want {
			t.Errorf("validHotelPhone(%q) = (%q, %v), want (%q, nil)", tc.in, got, fe, tc.want)
		}
	}

	for _, tc := range []struct {
		in       string
		wantCode string
	}{
		{in: "", wantCode: CodeRequired},
		{in: "+", wantCode: CodeRequired},
		{in: "+12-abc-3456", wantCode: CodeNotDigits},
		{in: "123456", wantCode: CodeInvalidFormat},
		{in: "1234567890123456", wantCode: CodeInvalidFormat},
	} {
		if _, fe := validHotelPhone("value", tc.in); fe == nil || fe.Code != tc.wantCode {
			t.Errorf("validHotelPhone(%q) = %v, want code %s", tc.in, fe, tc.wantCode)
		}
	}
}
