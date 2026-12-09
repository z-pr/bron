package handler

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"uuid"

	"github.com/go-chi/chi/v5"
)

var ErrInvalidUUIDFormat = errors.New("invalid UUID format")

func parseID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("%w: %w", ErrInvalidUUIDFormat, err)
	}
	return parsed, nil
}

const (
	passwordMin    = 8
	passwordMax    = 30
	nameMin        = 2
	nameMax        = 30
	emailMax       = 254
	phoneDigits    = 10
	defaultPage    = 20
	maxPageLimit   = 100
	maxPageOffset  = 1 << 24
	loginMin       = 3
	loginMax       = 50
	maxTopUpAmount = 500
)

func decodeBody[T any](w http.ResponseWriter, r *http.Request, dst *T) bool {
	defer r.Body.Close()

	err := json.UnmarshalRead(
		http.MaxBytesReader(w, r.Body, maxBodyBytes),
		dst,
		json.RejectUnknownMembers(true),
	)
	if err == nil {
		return true
	}

	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		writeError(w, r, newError(TooLarge, codeTooLarge,
			"Слишком большой запрос"))
		return false
	}

	if se, ok := errors.AsType[*json.SemanticError](err); ok {

		writeError(w, r, invalidFields(FieldError{
			fieldOf(se),
			"invalid_field",
			"Поле «" + fieldOf(
				se,
			) + "» заполнено неверно либо не поддерживается",
		}))
		return false
	}

	if _, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		writeError(w, r, invalidFields(FieldError{
			"body", "malformed_json",
			"Тело запроса пустое или не является корректным JSON",
		}))
		return false
	}

	writeError(w, r, errInternal)
	return false
}

func fieldOf(se *json.SemanticError) string {
	if len(se.JSONPointer) == 0 {
		return "body"
	}
	return se.JSONPointer.LastToken()
}

func validEmail(field, raw string) (string, *FieldError) {
	v := strings.ToLower(strings.TrimSpace(raw))

	switch {
	case v == "":
		return "", fieldRequired(field, "Укажите адрес электронной почты")
	case len(v) > emailMax:
		return "", fieldInvalid(field, codeTooLong,
			"Адрес почты не должен превышать 254 символа")
	}

	parts := strings.Split(v, "@")
	if len(parts) != 2 {
		return "", fieldInvalid(field, codeInvalidFormat, msgEmailExample)
	}

	local, domain := parts[0], parts[1]

	if local == "" || domain == "" ||
		strings.ContainsAny(v, " \t") ||
		strings.HasPrefix(domain, ".") ||
		strings.HasSuffix(domain, ".") ||
		strings.Contains(domain, "..") ||
		!strings.Contains(domain, ".") {
		return "", fieldInvalid(field, codeInvalidFormat, msgEmailExample)
	}

	return v, nil
}

func validPhone(field, raw string) (string, *FieldError) {
	replacer := strings.NewReplacer("(", "", ")", "", "-", "", " ", "", "+", "")
	v := replacer.Replace(strings.TrimSpace(raw))

	if len(v) == phoneDigits+1 && (v[0] == '7' || v[0] == '8') {
		v = v[1:]
	}

	switch {
	case v == "":
		return "", fieldRequired(field, "Укажите номер телефона")
	case len(v) != phoneDigits:
		return "", fieldInvalid(
			field,
			codeInvalidFormat,
			"Номер телефона должен содержать 10 цифр без кода страны, например 9161234567",
		)
	case strings.ContainsFunc(v, func(r rune) bool { return r < '0' || r > '9' }):
		return "", fieldInvalid(field, "not_digits",
			"Номер телефона может содержать только цифры")
	}

	return v, nil
}

func validName(raw string) (string, *FieldError) {
	return validNameField("name", raw)
}

func validNameField(field, raw string) (string, *FieldError) {
	v := strings.Join(strings.Fields(raw), " ")

	switch {
	case v == "":
		return "", fieldRequired(field, "Укажите имя")
	case len([]rune(v)) < nameMin:
		return "", fieldInvalid(field, codeTooShort,
			"Имя должно содержать не менее 2 символов")
	case len([]rune(v)) > nameMax:
		return "", fieldInvalid(field, codeTooLong,
			"Имя не должно превышать 30 символов")
	}

	return v, nil
}

func validLogin(raw string) (string, *FieldError) {
	const field = "login"

	v := strings.ToLower(strings.TrimSpace(raw))

	switch {
	case v == "":
		return "", fieldRequired(field, "Укажите логин")
	case len(v) < loginMin:
		return "", fieldInvalid(field, codeTooShort,
			"Логин должен содержать не менее 3 символов")
	case len(v) > loginMax:
		return "", fieldInvalid(field, codeTooLong,
			"Логин не должен превышать 50 символов")
	case strings.ContainsFunc(v, func(r rune) bool {
		return (r < 'a' || r > 'z') &&
			(r < '0' || r > '9') &&
			r != '.' && r != '_' && r != '-'
	}):
		return "", fieldInvalid(field, codeInvalidFormat,
			"Логин может содержать только латинские буквы, цифры и символы . _ -")
	}

	return v, nil
}

func parseURLUUID(
	r *http.Request,
	param, message string,
) (uuid.UUID, *FieldError) {
	id, err := parseID(chi.URLParam(r, param))
	if err != nil {
		return uuid.Nil(), fieldInvalid(param, codeInvalidUUID, message)
	}

	return id, nil
}

func validPassword(field, raw string) *FieldError {
	switch n := len(raw); {
	case n == 0:
		return fieldRequired(field, "Укажите пароль")
	case n < passwordMin:
		return fieldInvalid(field, codeTooShort,
			"Пароль должен содержать не менее 8 символов")
	case n > passwordMax:
		return fieldInvalid(field, codeTooLong,
			"Пароль не должен превышать 30 символов")
	}
	return nil
}

func fieldRequired(field, message string) *FieldError {
	return &FieldError{Field: field, Code: codeRequired, Message: message}
}

func fieldInvalid(field, code, message string) *FieldError {
	return &FieldError{Field: field, Code: code, Message: message}
}

func parsePage(
	q map[string][]string,
) (offset, limit uint64, fields []FieldError) {
	offset, limit = 0, defaultPage

	if raw := first(q, "limit"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		switch {
		case err != nil:
			fields = append(fields, *fieldInvalid("limit", codeInvalidNumber,
				"limit должен быть целым числом больше нуля"))
		case n == 0:
			fields = append(fields, *fieldInvalid("limit", codeTooSmall,
				"limit должен быть больше нуля"))
		case n > maxPageLimit:
			limit = maxPageLimit
		default:
			limit = n
		}
	}

	if raw := first(q, "offset"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		switch {
		case err != nil:
			fields = append(fields, *fieldInvalid("offset", codeInvalidNumber,
				"offset должен быть целым числом не меньше нуля"))
		case n > maxPageOffset:
			fields = append(fields, *fieldInvalid("offset", codeTooLarge,
				"Слишком большое значение offset"))
		default:
			offset = n
		}
	}

	return offset, limit, fields
}

func first(q map[string][]string, key string) string {
	if v, ok := q[key]; ok && len(v) > 0 {
		return v[0]
	}
	return ""
}
