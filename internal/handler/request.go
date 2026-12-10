package handler

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/pkg/validate"
	"github.com/z-pr/bron/pkg/xtime"
)

var ErrInvalidUUIDFormat = errors.New("invalid UUID format")

func parseID(id string) (uuid.UUID, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil(), fmt.Errorf("%w: %w", ErrInvalidUUIDFormat, err)
	}

	return parsed, nil
}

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
		writeError(w, r, newError(TooLarge, "too_large",
			"Слишком большой запрос"))
		return false
	}

	if se, ok := errors.AsType[*json.SemanticError](err); ok {
		field := fieldOf(se)
		switch {
		case errors.Is(se.Err, xtime.ErrInvalidDate):
			writeError(w, r, invalidFields(FieldError{
				field,
				codeInvalidDate,
				field + " должен быть датой в формате ГГГГ-ММ-ДД",
			}))
		case errors.Is(se.Err, xtime.ErrInvalidDuration):
			writeError(w, r, invalidFields(FieldError{
				field,
				codeInvalidFormat,
				"Некорректный формат длительности",
			}))
		default:
			writeError(w, r, invalidFields(FieldError{
				field,
				"invalid_field",
				"Поле «" + field + "» заполнено неверно либо не поддерживается",
			}))
		}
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

func decodeAndValidate[T any](
	w http.ResponseWriter,
	r *http.Request,
	dst *T,
) bool {
	if !decodeBody(w, r, dst) {
		return false
	}

	if err := validate.Struct(dst); err != nil {
		writeError(w, r, err)
		return false
	}

	return true
}

func decodeAndValidateUpdate[T any](
	w http.ResponseWriter,
	r *http.Request,
	dst *T,
) bool {
	if !decodeBody(w, r, dst) {
		return false
	}

	if err := validate.Update(dst); err != nil {
		writeError(w, r, err)
		return false
	}

	return true
}

func fieldOf(se *json.SemanticError) string {
	if len(se.JSONPointer) == 0 {
		return "body"
	}

	return se.JSONPointer.LastToken()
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

func fieldRequired(field, message string) *FieldError {
	return &FieldError{Field: field, Code: codeRequired, Message: message}
}

func fieldInvalid(field, code, message string) *FieldError {
	return &FieldError{Field: field, Code: code, Message: message}
}

func parsePage(
	q map[string][]string,
) (offset, limit uint64, fields []FieldError) {
	if raw := first(q, "limit"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		switch {
		case err != nil:
			fields = append(fields, *fieldInvalid("limit", codeInvalidNumber,
				"limit должен быть целым числом больше нуля"))
		case n == 0:
			fields = append(fields, *fieldInvalid("limit", codeTooSmall,
				"limit должен быть больше нуля"))
		default:
			limit = n
		}
	}

	if raw := first(q, "offset"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			fields = append(fields, *fieldInvalid("offset", codeInvalidNumber,
				"offset должен быть целым числом не меньше нуля"))
		} else {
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
