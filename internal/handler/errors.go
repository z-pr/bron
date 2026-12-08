package handler

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/repository"
	"github.com/z-pr/bron/internal/service"
)

type Kind int

const (
	Invalid Kind = iota
	Unauthenticated
	NotFound
	Conflict
	TooLarge
	Internal
)

type Error struct {
	Err     error
	Code    string
	Message string
	Fields  []FieldError
	Kind    Kind
}

type FieldError struct {
	Field   string `json:"field"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

func (e *Error) Unwrap() error { return e.Err }

func newError(kind Kind, code, message string) *Error {
	return &Error{Kind: kind, Code: code, Message: message}
}

func invalidFields(fields ...FieldError) *Error {
	return &Error{
		Kind:    Invalid,
		Code:    "validation_failed",
		Message: "Проверьте правильность заполнения полей.",
		Fields:  fields,
	}
}

func translate(err error) *Error {
	if ae, ok := errors.AsType[*Error](err); ok {
		return ae
	}

	switch {
	case errors.Is(err, service.ErrInvalidCredentials):
		return newError(Unauthenticated, "invalid_credentials",
			"Неверная почта, телефон или пароль.")

	case errors.Is(err, repository.ErrUserNotFound):
		return newError(NotFound, "account_not_found",
			"Профиль не найден или был удалён.")

	case errors.Is(err, repository.ErrSessionNotFound):
		return newError(NotFound, "session_not_found",
			"Сеанс не найден или уже завершён.")

	case errors.Is(err, repository.ErrStaffNotFound):
		return newError(NotFound, "staff_not_found",
			"Сотрудник не найден.")

	case errors.Is(err, repository.ErrStaffNotActivatedOrNotFound):
		return newError(Conflict, "staff_inactive",
			"Сотрудник не найден, заблокирован или ещё не активирован.")

	case errors.Is(err, repository.ErrStaffNotBlockedOrNotFound):
		return newError(NotFound, "staff_not_blocked",
			"Сотрудник не найден или не заблокирован.")

	case errors.Is(err, repository.ErrAccountNotFound):
		return newError(NotFound, "account_not_found",
			"Счёт не найден.")

	case errors.Is(err, repository.ErrTopUpNotFound):
		return newError(NotFound, "top_up_not_found",
			"Пополнение не найдено.")

	case errors.Is(err, repository.ErrActivationLinkNotFound):
		return newError(NotFound, "activation_link_not_found",
			"Ссылка активации не найдена.")

	case errors.Is(err, repository.ErrStaffNotPendingOrNotFound):
		return newError(Conflict, "staff_not_pending",
			"Сотрудник не найден или уже активирован.")

	case errors.Is(err, repository.ErrActivationLinkExpiredOrActivated):
		return newError(Conflict, "activation_link_unavailable",
			"Ссылка активации истекла или уже использована.")

	case errors.Is(err, repository.ErrActivationLinkAlreadyExists):
		return newError(Conflict, "activation_link_exists",
			"У сотрудника уже есть активная ссылка активации.")

	case errors.Is(err, repository.ErrHotelNotFound):
		return newError(NotFound, "hotel_not_found",
			"Отель не найден.")

	case errors.Is(err, repository.ErrHotelContactNotFound):
		return newError(NotFound, "hotel_contact_not_found",
			"Контакт отеля не найден.")

	case errors.Is(err, repository.ErrHotelRoomClassNotFound):
		return newError(NotFound, "hotel_room_class_not_found",
			"Класс номера не найден.")

	case errors.Is(err, repository.ErrHotelRoomNotFound):
		return newError(NotFound, "hotel_room_not_found",
			"Номер не найден.")

	case errors.Is(err, repository.ErrStaffActivityNotFound):
		return newError(NotFound, "staff_activity_not_found",
			"Запись активности не найдена.")

	case errors.Is(err, repository.ErrBookingNotFound):
		return newError(NotFound, "booking_not_found",
			"Бронирование не найдено.")

	case errors.Is(err, repository.ErrBookingCannotCancel):
		return newError(Conflict, "booking_cannot_cancel",
			"Это бронирование нельзя отменить.")

	case errors.Is(err, repository.ErrBookingCannotComplete):
		return newError(Conflict, "booking_cannot_complete",
			"Это бронирование нельзя завершить.")

	case errors.Is(err, repository.ErrHotelRoomUnavailable):
		return newError(Conflict, "hotel_room_unavailable",
			"Номер или отель сейчас недоступны для бронирования.")

	case errors.Is(err, repository.ErrGuestsExceedCapacity):
		return newError(Invalid, "guests_exceed_capacity",
			"Количество гостей превышает вместимость номера.")

	case errors.Is(err, repository.ErrInsufficientFunds):
		return newError(Conflict, "insufficient_funds",
			"Недостаточно средств на счёте.")

	case errors.Is(err, repository.ErrRoomAlreadyBooked):
		return newError(Conflict, "room_already_booked",
			"Номер уже забронирован на выбранные даты.")

	case errors.Is(err, repository.ErrInvalidBookingDates):
		return newError(Invalid, "invalid_booking_dates",
			"Дата выезда должна быть позже даты заезда.")

	case errors.Is(err, repository.ErrRefundNotFound):
		return newError(NotFound, "refund_not_found",
			"Возврат не найден.")

	case errors.Is(err, ErrInvalidUUIDFormat):
		return newError(Internal, "internal", internalMessage)

	case errors.Is(err, pgx.ErrNoRows):
		return newError(NotFound, "not_found", "Ничего не найдено.")
	}

	if pe, ok := errors.AsType[*pgconn.PgError](err); ok {
		return translatePg(pe)
	}

	return newError(Internal, "internal", internalMessage)
}

const internalMessage = "Произошла ошибка. Попробуйте повторить позже."

func refreshFailure(err error) error {
	if errors.Is(err, repository.ErrSessionNotFound) {
		return newError(Unauthenticated, "invalid_refresh_token",
			"Сеанс истёк или уже завершён. Войдите заново.")
	}
	return err
}

func maskLoginFailure(err error) error {
	var ae *Error
	if errors.As(err, &ae) && ae.Kind == Invalid {
		return err
	}

	if errors.Is(err, repository.ErrUserNotFound) ||
		errors.Is(err, service.ErrInvalidCredentials) {
		return newError(Unauthenticated, "invalid_credentials",
			"Неверная почта, телефон или пароль.")
	}

	return err
}

func maskStaffLoginFailure(err error) error {
	var ae *Error
	if errors.As(err, &ae) && ae.Kind == Invalid {
		return err
	}

	if errors.Is(err, repository.ErrStaffNotFound) ||
		errors.Is(err, service.ErrInvalidCredentials) {
		return newError(Unauthenticated, "invalid_credentials",
			"Неверный логин или пароль.")
	}

	return err
}

func translatePg(pe *pgconn.PgError) *Error {
	switch pe.Code {
	case "23505":
		switch pe.ConstraintName {
		case "uq_users_email":
			return conflictField("email", "email_taken",
				"Такая почта уже занята. Войдите или восстановите пароль.")
		case "uq_users_phone_number":
			return conflictField("phone_number", "phone_taken",
				"Такой номер телефона уже занят.")
		case "uq_sessions_token_hash":
			return newError(Conflict, "token_taken",
				"Не удалось создать сеанс. Попробуйте ещё раз.")
		case "uq_staff_login":
			return conflictField("login", "login_taken",
				"Такой логин уже занят.")
		case "uq_hotel_contacts_hotel_kind_value":
			return conflictField("value", "contact_exists",
				"Такой контакт уже добавлен для этого отеля.")
		case "uq_hotel_room_classes_hotel_name":
			return conflictField("name", "room_class_exists",
				"Класс номера с таким названием уже существует в этом отеле.")
		case "uq_hotel_rooms_hotel_name":
			return conflictField("name", "room_name_taken",
				"Номер с таким названием уже существует в этом отеле.")
		}
		return newError(Conflict, "already_exists",
			"Такая запись уже существует.")

	case "23503":
		return newError(NotFound, "not_found",
			"Запись не найдена или была удалена.")

	case "22001":
		return invalidFields(FieldError{
			pe.ColumnName, "too_long",
			"Значение поля «" + pe.ColumnName + "» слишком длинное.",
		})

	case "23502":
		return invalidFields(FieldError{
			pe.ColumnName, "required",
			"Поле «" + pe.ColumnName + "» не заполнено.",
		})

	case "23514":
		return invalidFields(FieldError{
			pe.ColumnName, "invalid_value",
			"Поле «" + pe.ColumnName + "» заполнено неверно.",
		})
	}

	return newError(Internal, "internal", internalMessage)
}

func conflictField(field, code, message string) *Error {
	e := invalidFields(FieldError{field, code, message})
	e.Kind = Conflict
	e.Code = code
	e.Message = message
	return e
}

func (k Kind) status() int {
	switch k {
	case Invalid:
		return http.StatusBadRequest
	case Unauthenticated:
		return http.StatusUnauthorized
	case NotFound:
		return http.StatusNotFound
	case Conflict:
		return http.StatusConflict
	case TooLarge:
		return http.StatusRequestEntityTooLarge
	case Internal:
		return http.StatusInternalServerError
	}
	return http.StatusInternalServerError
}
