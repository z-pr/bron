package service

import (
	"strings"
)

const (
	CodeRequired      = "required"
	CodeTooShort      = "too_short"
	CodeTooLong       = "too_long"
	CodeTooSmall      = "too_small"
	CodeTooLarge      = "too_large"
	CodeInvalidFormat = "invalid_format"
	CodeNotDigits     = "not_digits"
	CodeInvalidValue  = "invalid_value"
	CodeEmptyUpdate   = "empty_update"
	CodeDateInPast    = "date_in_past"
	CodeInvalidRange  = "invalid_range"
)

const (
	PasswordMin         = 8
	PasswordMax         = 30
	NameMin             = 2
	NameMax             = 30
	EmailMax            = 254
	PhoneDigits         = 10
	HotelPhoneMinDigits = 7
	HotelPhoneMaxDigits = 15
	LoginMin            = 3
	LoginMax            = 50
	MaxTopUpAmount      = 500
	DefaultPageLimit    = 20
	MaxPageLimit        = 100
	MaxPageOffset       = 1 << 24

	hotelNameMax     = 120
	hotelCountryMax  = 100
	hotelCityMax     = 100
	hotelAddressMax  = 250
	roomClassNameMax = 50
	roomNameMax      = 50
	webURLMax        = 254
)

type FieldError struct {
	Field string
	Code  string
}

type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string { return "validation failed" }

func invalidFields(fields ...FieldError) error {
	return &ValidationError{Fields: fields}
}

func validEmail(field, raw string) (string, *FieldError) {
	v := strings.ToLower(strings.TrimSpace(raw))

	switch {
	case v == "":
		return "", &FieldError{Field: field, Code: CodeRequired}
	case len(v) > EmailMax:
		return "", &FieldError{Field: field, Code: CodeTooLong}
	}

	parts := strings.Split(v, "@")
	if len(parts) != 2 {
		return "", &FieldError{Field: field, Code: CodeInvalidFormat}
	}

	local, dom := parts[0], parts[1]

	if local == "" || dom == "" ||
		strings.ContainsAny(v, " \t") ||
		strings.HasPrefix(dom, ".") ||
		strings.HasSuffix(dom, ".") ||
		strings.Contains(dom, "..") ||
		!strings.Contains(dom, ".") {
		return "", &FieldError{Field: field, Code: CodeInvalidFormat}
	}

	return v, nil
}

func validPhone(field, raw string) (string, *FieldError) {
	replacer := strings.NewReplacer("(", "", ")", "", "-", "", " ", "", "+", "")
	v := replacer.Replace(strings.TrimSpace(raw))

	if len(v) == PhoneDigits+1 && (v[0] == '7' || v[0] == '8') {
		v = v[1:]
	}

	switch {
	case v == "":
		return "", &FieldError{Field: field, Code: CodeRequired}
	case len(v) != PhoneDigits:
		return "", &FieldError{Field: field, Code: CodeInvalidFormat}
	case strings.ContainsFunc(v, func(r rune) bool { return r < '0' || r > '9' }):
		return "", &FieldError{Field: field, Code: CodeNotDigits}
	}

	return v, nil
}

func validHotelPhone(field, raw string) (string, *FieldError) {
	trimmed := strings.TrimSpace(raw)
	hasPlus := strings.HasPrefix(trimmed, "+")
	if hasPlus {
		trimmed = trimmed[1:]
	}

	replacer := strings.NewReplacer("(", "", ")", "", "-", "", " ", "")
	digits := replacer.Replace(trimmed)

	switch {
	case digits == "":
		return "", &FieldError{Field: field, Code: CodeRequired}
	case strings.ContainsFunc(digits, func(r rune) bool { return r < '0' || r > '9' }):
		return "", &FieldError{Field: field, Code: CodeNotDigits}
	case len(digits) < HotelPhoneMinDigits || len(digits) > HotelPhoneMaxDigits:
		return "", &FieldError{Field: field, Code: CodeInvalidFormat}
	}

	if hasPlus {
		return "+" + digits, nil
	}

	return digits, nil
}

func validIdentifier(raw string) (string, *FieldError) {
	v := strings.TrimSpace(raw)
	switch {
	case v == "":
		return "", &FieldError{Field: "unq", Code: CodeRequired}
	case strings.Contains(v, "@"):
		return validEmail("unq", v)
	default:
		return validPhone("unq", v)
	}
}

func validNameField(field, raw string) (string, *FieldError) {
	v := strings.Join(strings.Fields(raw), " ")

	switch {
	case v == "":
		return "", &FieldError{Field: field, Code: CodeRequired}
	case len([]rune(v)) < NameMin:
		return "", &FieldError{Field: field, Code: CodeTooShort}
	case len([]rune(v)) > NameMax:
		return "", &FieldError{Field: field, Code: CodeTooLong}
	}

	return v, nil
}

func validLogin(raw string) (string, *FieldError) {
	const field = "login"

	v := strings.ToLower(strings.TrimSpace(raw))

	switch {
	case v == "":
		return "", &FieldError{Field: field, Code: CodeRequired}
	case len(v) < LoginMin:
		return "", &FieldError{Field: field, Code: CodeTooShort}
	case len(v) > LoginMax:
		return "", &FieldError{Field: field, Code: CodeTooLong}
	case strings.ContainsFunc(v, func(r rune) bool {
		return (r < 'a' || r > 'z') &&
			(r < '0' || r > '9')
	}):
		return "", &FieldError{Field: field, Code: CodeInvalidFormat}
	}

	return v, nil
}

func validPassword(field, raw string) *FieldError {
	switch n := len(raw); {
	case n == 0:
		return &FieldError{Field: field, Code: CodeRequired}
	case n < PasswordMin:
		return &FieldError{Field: field, Code: CodeTooShort}
	case n > PasswordMax:
		return &FieldError{Field: field, Code: CodeTooLong}
	}

	return nil
}

func validTextField(field, raw string, maxLen int) (string, *FieldError) {
	v := strings.Join(strings.Fields(raw), " ")

	switch {
	case v == "":
		return "", &FieldError{Field: field, Code: CodeRequired}
	case len([]rune(v)) > maxLen:
		return "", &FieldError{Field: field, Code: CodeTooLong}
	}

	return v, nil
}

func normalizePage(offset, limit uint64) (uint64, uint64, *FieldError) {
	if offset > MaxPageOffset {
		return 0, 0, &FieldError{Field: "offset", Code: CodeTooLarge}
	}

	switch {
	case limit == 0:
		limit = DefaultPageLimit
	case limit > MaxPageLimit:
		limit = MaxPageLimit
	}

	return offset, limit, nil
}
