package validate

import (
	"errors"
	"strings"
	"testing"
)

type testNull[T any] struct {
	Val   T
	Valid bool
}

func some[T any](v T) testNull[T] {
	return testNull[T]{Val: v, Valid: true}
}

func TestEmail(t *testing.T) {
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
		got, fe := Email("email", tc.in)

		if tc.wantErr {
			if fe == nil {
				t.Errorf("Email(%q) accepted, want rejection", tc.in)
			}
			continue
		}
		if fe != nil {
			t.Errorf("Email(%q) rejected: %s", tc.in, fe.Code)
			continue
		}
		if got != tc.want {
			t.Errorf("Email(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestEmailTooLong(t *testing.T) {
	long := make([]byte, 0, EmailMax+8)
	for range EmailMax + 2 {
		long = append(long, 'a')
	}
	long = append(long, '@', 'b', '.', 'c', 'o')

	if _, fe := Email("email", string(long)); fe == nil {
		t.Fatal("want rejection for an over-long address")
	} else if fe.Code != CodeTooLong {
		t.Fatalf("want too_long, got %q", fe.Code)
	}
}

func TestPhoneNormalises(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{in: "9161234567", want: "9161234567"},
		{in: "+7 (916) 123-45-67", want: "9161234567"},
		{in: "89161234567", want: "9161234567"},
		{in: "7-916-123-45-67", want: "9161234567"},
		{in: " 916 123 45 67 ", want: "9161234567"},
	} {
		got, fe := Phone("phone_number", tc.in)
		if fe != nil {
			t.Errorf("Phone(%q) rejected: %s", tc.in, fe.Code)
			continue
		}
		if got != tc.want {
			t.Errorf("Phone(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPhoneRejects(t *testing.T) {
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
		_, fe := Phone("phone_number", tc.in)
		if fe == nil {
			t.Errorf("Phone(%q) accepted, want %s", tc.in, tc.wantErr)
			continue
		}
		if fe.Code != tc.wantErr {
			t.Errorf("Phone(%q) code = %q, want %q", tc.in, fe.Code, tc.wantErr)
		}
	}
}

func TestHotelPhone(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want string
	}{
		{in: "+7 (916) 123-45-67", want: "+79161234567"},
		{in: "+44 20 7946 0958", want: "+442079460958"},
		{in: "1234567", want: "1234567"},
		{in: "123456789012345", want: "123456789012345"},
	} {
		got, fe := HotelPhone("value", tc.in)
		if fe != nil || got != tc.want {
			t.Errorf("HotelPhone(%q) = (%q, %v), want (%q, nil)", tc.in, got, fe, tc.want)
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
		if _, fe := HotelPhone("value", tc.in); fe == nil || fe.Code != tc.wantCode {
			t.Errorf("HotelPhone(%q) = %v, want code %s", tc.in, fe, tc.wantCode)
		}
	}
}

func TestName(t *testing.T) {
	got, fe := Name("name", "  Anna   Petrowna ")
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
		if _, fe := Name("name", tc.in); fe == nil || fe.Code != tc.wantErr {
			t.Errorf("Name(%q) = %v, want %s", tc.in, fe, tc.wantErr)
		}
	}
}

func TestPassword(t *testing.T) {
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
		fe := Password("password", tc.in)
		if tc.wantErr == "" {
			if fe != nil {
				t.Errorf("Password(%q) rejected: %s", tc.in, fe.Code)
			}
			continue
		}
		if fe == nil || fe.Code != tc.wantErr {
			t.Errorf("Password(%q) = %v, want %s", tc.in, fe, tc.wantErr)
		}
	}
}

func TestLogin(t *testing.T) {
	got, fe := Login("login", "  Manager1  ")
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
		if _, fe := Login("login", tc.in); fe == nil || fe.Code != tc.wantErr {
			t.Errorf("Login(%q) = %v, want %s", tc.in, fe, tc.wantErr)
		}
	}
}

func TestStructNormalizesAndCollectsErrors(t *testing.T) {
	type createDTO struct {
		Name       string  `json:"name" validate:"name"`
		Email      string  `json:"email" validate:"email"`
		Phone      string  `json:"phone_number" validate:"phone"`
		MaxPersons int16   `json:"max_persons" validate:"gt=0"`
		NightPrice float64 `json:"night_price" validate:"gt=0"`
	}

	ok := createDTO{
		Name:       "  Anna   Petrowna ",
		Email:      "Anna@Example.COM",
		Phone:      "+7 (916) 123-45-67",
		MaxPersons: 2,
		NightPrice: 1500,
	}
	if err := Struct(&ok); err != nil {
		t.Fatalf("Struct(ok): %v", err)
	}
	if ok.Name != "Anna Petrowna" || ok.Email != "anna@example.com" || ok.Phone != "9161234567" {
		t.Fatalf("not normalized in place: %+v", ok)
	}

	bad := createDTO{Name: "A", Email: "bad", MaxPersons: 0, NightPrice: -5}
	err := Struct(&bad)
	var ve *Error
	if !errors.As(err, &ve) {
		t.Fatalf("got %v, want *Error", err)
	}
	if len(ve.Fields) != 5 {
		t.Fatalf("fields = %+v, want 5 errors", ve.Fields)
	}
}

func TestUpdateNullableHandling(t *testing.T) {
	type updateDTO struct {
		Untagged testNull[string]
		Name     testNull[string]  `json:"name" validate:"name"`
		Price    testNull[float64] `json:"night_price" validate:"gt=0"`
	}

	var empty updateDTO
	err := Update(&empty)
	var ve *Error
	if !errors.As(err, &ve) || len(ve.Fields) != 1 || ve.Fields[0].Code != CodeEmptyUpdate {
		t.Fatalf("empty update = %v, want CodeEmptyUpdate", err)
	}

	onlyUntagged := updateDTO{Untagged: some("x")}
	if err := Update(&onlyUntagged); err != nil {
		t.Fatalf("only untagged valid field failed: %v", err)
	}

	partial := updateDTO{Name: some("  Grand   Hotel  ")}
	if err := Update(&partial); err != nil {
		t.Fatalf("partial valid update failed: %v", err)
	}
	if partial.Name.Val != "Grand Hotel" {
		t.Fatalf("partial.Name.Val = %q, want Grand Hotel", partial.Name.Val)
	}
}

func TestUnknownRulePanics(t *testing.T) {
	type badTag struct {
		X string `validate:"bogus"`
	}

	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on unknown validate rule")
		}
	}()

	_ = Struct(&badTag{X: "a"})
}
