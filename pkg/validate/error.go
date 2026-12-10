package validate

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

type FieldError struct {
	Field string
	Code  string
}

type Error struct {
	Fields []FieldError
}

func (e *Error) Error() string { return "validation failed" }

func Fields(fields ...FieldError) error {
	return &Error{Fields: fields}
}
