package handler

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/repository"
	"github.com/z-pr/bron/internal/service"
	"github.com/z-pr/bron/pkg/validate"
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

	Fields []FieldError

	Kind Kind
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

const (
	codeInternal           = "internal"
	codeValidationFailed   = "validation_failed"
	codeInvalidCredentials = "invalid_credentials"
	codeNotFound           = "not_found"
	codeAccountNotFound    = "account_not_found"
	codeRequired           = "required"
	codeTooLong            = "too_long"
	codeTooSmall           = "too_small"
	codeInvalidFormat      = "invalid_format"
	codeInvalidNumber      = "invalid_number"
	codeInvalidUUID        = "invalid_uuid"
	codeInvalidValue       = "invalid_value"
	codeInvalidDate        = "invalid_date"
	codeConflictingParams  = "conflicting_params"
)

const (
	msgInternal             = "Произошла ошибка. Попробуйте повторить позже"
	msgInvalidCredentials   = "Неверная почта, телефон или пароль"
	msgEmailExample         = "Некорректный адрес электронной почты, пример: name@example.com"
	msgRefreshTokenRequired = "Укажите refresh_token"
	msgRefreshTokenHdrReq   = "Укажите заголовок Refresh-Token с токеном выхода"
	msgUnqRequired          = "Укажите почту или номер телефона"
	msgIDConflictsPage      = "Параметр id не сочетается с limit и offset"
	msgCheckOutAfterCheckIn = "Дата выезда должна быть позже даты заезда"
	msgHotelIDUUID          = "hotel_id должен быть UUID"
	msgStaffIDUUID          = "staff_id должен быть UUID"
	msgRoomIDUUID           = "room_id должен быть UUID"
	msgClassIDUUID          = "class_id должен быть UUID"
	msgUserIDUUID           = "id пользователя должен быть UUID"
	msgBookingIDUUID        = "id бронирования должен быть UUID"
	msgActivationLinkIDUUID = "id ссылки активации должен быть UUID"
	msgSessionIDUUID        = "id сеанса должен быть UUID"
	msgTopUpIDUUID          = "id пополнения должен быть UUID"
	msgRefundIDUUID         = "id возврата должен быть UUID"
	msgAccountIDUUID        = "id счёта должен быть UUID"
	msgStaffUUID            = "id сотрудника должен быть UUID"
	msgHotelCountryRequired = "Укажите страну"
	msgHotelCountryTooLong  = "Название страны не должно превышать 100 символов"
	msgHotelCityRequired    = "Укажите город"
	msgHotelCityTooLong     = "Название города не должно превышать 100 символов"
	msgHotelAddressRequired = "Укажите адрес"
	msgHotelAddressTooLong  = "Адрес не должен превышать 250 символов"
)

var (
	errInternal           = newError(Internal, codeInternal, msgInternal)
	errInvalidCredentials = newError(
		Unauthenticated,
		codeInvalidCredentials,
		msgInvalidCredentials,
	)
)

func invalidFields(fields ...FieldError) *Error {
	return &Error{
		Kind:    Invalid,
		Code:    codeValidationFailed,
		Message: "Проверьте правильность заполнения полей",
		Fields:  fields,
	}
}

func translate(err error) *Error {
	if ae, ok := errors.AsType[*Error](err); ok {
		return ae
	}

	if ve, ok := errors.AsType[*validate.Error](err); ok {
		fields := make([]FieldError, len(ve.Fields))
		for i, f := range ve.Fields {
			fields[i] = FieldError{
				Field:   f.Field,
				Code:    f.Code,
				Message: validationMessage(f.Field, f.Code),
			}
		}
		return invalidFields(fields...)
	}

	switch {
	case errors.Is(err, service.ErrInvalidCredentials):
		return errInvalidCredentials

	case errors.Is(err, service.ErrInvalidRefreshToken):
		return newError(Unauthenticated, "invalid_refresh_token",
			"Сеанс истёк или уже завершён. Войдите заново")

	case errors.Is(err, repository.ErrUserNotFound):
		return newError(NotFound, codeAccountNotFound,
			"Профиль не найден или был удалён")

	case errors.Is(err, repository.ErrSessionNotFound):
		return newError(NotFound, "session_not_found",
			"Сеанс не найден или уже завершён")

	case errors.Is(err, repository.ErrStaffNotFound):
		return newError(NotFound, "staff_not_found",
			"Сотрудник не найден")

	case errors.Is(err, repository.ErrStaffNotActivatedOrNotFound):
		return newError(Conflict, "staff_inactive",
			"Сотрудник не найден, заблокирован или ещё не активирован")

	case errors.Is(err, repository.ErrStaffNotBlockedOrNotFound):
		return newError(NotFound, "staff_not_blocked",
			"Сотрудник не найден или не заблокирован")

	case errors.Is(err, repository.ErrAccountNotFound):
		return newError(NotFound, codeAccountNotFound,
			"Счёт не найден")

	case errors.Is(err, repository.ErrTopUpNotFound):
		return newError(NotFound, "top_up_not_found",
			"Пополнение не найдено")

	case errors.Is(err, repository.ErrActivationLinkNotFound):
		return newError(NotFound, "activation_link_not_found",
			"Ссылка активации не найдена")

	case errors.Is(err, repository.ErrStaffNotPendingOrNotFound):
		return newError(Conflict, "staff_not_pending",
			"Сотрудник не найден или уже активирован")

	case errors.Is(err, repository.ErrActivationLinkExpiredOrActivated):
		return newError(Conflict, "activation_link_unavailable",
			"Ссылка активации истекла или уже использована")

	case errors.Is(err, repository.ErrActivationLinkAlreadyExists):
		return newError(Conflict, "activation_link_exists",
			"У сотрудника уже есть активная ссылка активации")

	case errors.Is(err, repository.ErrHotelNotFound):
		return newError(NotFound, "hotel_not_found",
			"Отель не найден")

	case errors.Is(err, repository.ErrHotelContactNotFound):
		return newError(NotFound, "hotel_contact_not_found",
			"Контакт отеля не найден")

	case errors.Is(err, repository.ErrHotelRoomClassNotFound):
		return newError(NotFound, "hotel_room_class_not_found",
			"Класс номера не найден")

	case errors.Is(err, repository.ErrHotelRoomNotFound):
		return newError(NotFound, "hotel_room_not_found",
			"Номер не найден")

	case errors.Is(err, repository.ErrStaffActivityNotFound):
		return newError(NotFound, "staff_activity_not_found",
			"Запись активности не найдена")

	case errors.Is(err, repository.ErrBookingNotFound):
		return newError(NotFound, "booking_not_found",
			"Бронирование не найдено")

	case errors.Is(err, repository.ErrBookingCannotCancel):
		return newError(Conflict, "booking_cannot_cancel",
			"Это бронирование нельзя отменить")

	case errors.Is(err, repository.ErrBookingCannotComplete):
		return newError(Conflict, "booking_cannot_complete",
			"Это бронирование нельзя завершить")

	case errors.Is(err, repository.ErrHotelRoomUnavailable):
		return newError(Conflict, "hotel_room_unavailable",
			"Номер или отель сейчас недоступны для бронирования")

	case errors.Is(err, repository.ErrGuestsExceedCapacity):
		return newError(Invalid, "guests_exceed_capacity",
			"Количество гостей превышает вместимость номера")

	case errors.Is(err, repository.ErrInsufficientFunds):
		return newError(Conflict, "insufficient_funds",
			"Недостаточно средств на счёте")

	case errors.Is(err, repository.ErrInvalidBookingDates):
		return newError(Invalid, "invalid_booking_dates",
			msgCheckOutAfterCheckIn)

	case errors.Is(err, repository.ErrRefundNotFound):
		return newError(NotFound, "refund_not_found",
			"Возврат не найден")

	case errors.Is(err, ErrInvalidUUIDFormat):
		return errInternal

	case errors.Is(err, pgx.ErrNoRows):
		return newError(NotFound, codeNotFound, "Ничего не найдено")
	}

	if pe, ok := errors.AsType[*pgconn.PgError](err); ok {
		return translatePg(pe)
	}

	return errInternal
}

func validationMessage(field, code string) string {
	switch field {
	case "email":
		switch code {
		case validate.CodeRequired:
			return "Укажите адрес электронной почты"
		case validate.CodeTooLong:
			return "Адрес почты не должен превышать 254 символа"
		case validate.CodeInvalidFormat:
			return msgEmailExample
		}
	case "phone_number":
		switch code {
		case validate.CodeRequired:
			return "Укажите номер телефона"
		case validate.CodeInvalidFormat:
			return "Номер телефона должен содержать 10 цифр без кода страны, например 9161234567"
		case validate.CodeNotDigits:
			return "Номер телефона может содержать только цифры"
		}
	case "unq":
		switch code {
		case validate.CodeRequired:
			return msgUnqRequired
		case validate.CodeTooLong:
			return "Адрес почты не должен превышать 254 символа"
		case validate.CodeNotDigits:
			return "Номер телефона может содержать только цифры"
		case validate.CodeInvalidFormat:
			return "Укажите корректную почту или 10-значный номер телефона"
		}
	case "name":
		switch code {
		case validate.CodeRequired:
			return "Укажите название или имя"
		case validate.CodeTooShort:
			return "Имя должно содержать не менее 2 символов"
		case validate.CodeTooLong:
			return "Превышена максимальная длина поля «name»"
		}
	case "first_name", "last_name":
		switch code {
		case validate.CodeRequired:
			return "Укажите имя"
		case validate.CodeTooShort:
			return "Имя должно содержать не менее 2 символов"
		case validate.CodeTooLong:
			return "Имя не должно превышать 30 символов"
		}
	case "login":
		switch code {
		case validate.CodeRequired:
			return "Укажите логин"
		case validate.CodeTooShort:
			return "Логин должен содержать не менее 3 символов"
		case validate.CodeTooLong:
			return "Логин не должен превышать 50 символов"
		case validate.CodeInvalidFormat:
			return "Логин может содержать только латинские буквы и цифры"
		}
	case "password", "new_password":
		switch code {
		case validate.CodeRequired:
			return "Укажите пароль"
		case validate.CodeTooShort:
			return "Пароль должен содержать не менее 8 символов"
		case validate.CodeTooLong:
			return "Пароль не должен превышать 30 символов"
		}
	case "refresh_token":
		return msgRefreshTokenRequired
	case "Refresh-Token":
		return msgRefreshTokenHdrReq
	case "secret":
		return "Укажите секрет ссылки активации"
	case "amount":
		switch code {
		case validate.CodeTooSmall:
			return "Сумма пополнения должна быть больше нуля"
		case validate.CodeTooLarge:
			return "Максимальная сумма одного пополнения — 500"
		}
	case "body":
		return "Укажите хотя бы одно поле для обновления"
	case "offset":
		return "Слишком большое значение offset"
	case "status":
		return "Недопустимое значение статуса"
	case "country":
		if code == validate.CodeRequired {
			return msgHotelCountryRequired
		}
		return msgHotelCountryTooLong
	case "city":
		if code == validate.CodeRequired {
			return msgHotelCityRequired
		}
		return msgHotelCityTooLong
	case "address":
		if code == validate.CodeRequired {
			return msgHotelAddressRequired
		}
		return msgHotelAddressTooLong
	case "kind":
		return "Недопустимый тип"
	case "value":
		switch code {
		case validate.CodeRequired:
			return "Укажите значение"
		case validate.CodeTooLong:
			return "Значение не должно превышать 254 символа"
		case validate.CodeNotDigits:
			return "Номер телефона может содержать только цифры"
		case validate.CodeInvalidFormat:
			return "Некорректный формат значения"
		}
	case "max_persons":
		return "Количество мест должно быть больше нуля"
	case "night_price":
		return "Цена за ночь должна быть больше нуля"
	case "min_persons":
		return "min_persons должен быть целым числом больше нуля"
	case "min_price":
		return "min_price должен быть числом больше нуля"
	case "max_price":
		return "max_price должен быть числом больше нуля"
	case "check_in":
		return "Дата заезда не может быть в прошлом"
	case "check_out":
		return msgCheckOutAfterCheckIn
	case "guests":
		return "Количество гостей должно быть больше нуля"
	case "entity_type":
		return "Допустимые типы сущности: hotel, hotel_contact, hotel_room_class, hotel_room"
	case "action":
		return "Допустимые действия: create, update, delete, status_change"
	}

	return "Поле «" + field + "» заполнено неверно"
}

func translatePg(pe *pgconn.PgError) *Error {
	switch pe.Code {
	case "23505":
		switch pe.ConstraintName {
		case "uq_users_email":
			return conflictField("email", "email_taken",
				"Такая почта уже занята. Войдите или восстановите пароль")
		case "uq_users_phone_number":
			return conflictField("phone_number", "phone_taken",
				"Такой номер телефона уже занят")
		case "uq_sessions_token_hash":
			return newError(Conflict, "token_taken",
				"Не удалось создать сеанс. Попробуйте ещё раз")
		case "uq_staff_login":
			return conflictField("login", "login_taken",
				"Такой логин уже занят")
		case "uq_hotel_contacts_hotel_kind_value":
			return conflictField("value", "contact_exists",
				"Такой контакт уже добавлен для этого отеля")
		case "uq_hotel_room_classes_hotel_name":
			return conflictField("name", "room_class_exists",
				"Класс номера с таким названием уже существует в этом отеле")
		case "uq_hotel_rooms_hotel_name":
			return conflictField("name", "room_name_taken",
				"Номер с таким названием уже существует в этом отеле")
		}
		return newError(Conflict, "already_exists",
			"Такая запись уже существует")

	case "23P01":
		if pe.ConstraintName == "ex_hotel_bookings_room_dates" {
			return newError(Conflict, "room_already_booked",
				"Номер уже забронирован на выбранные даты")
		}
		return newError(Conflict, "already_exists",
			"Такая запись уже существует")

	case "23503":
		return newError(NotFound, codeNotFound,
			"Запись не найдена или была удалена")

	case "22001":
		return invalidFields(FieldError{
			pe.ColumnName, codeTooLong,
			"Значение поля \"" + pe.ColumnName + "\" слишком длинное",
		})

	case "23502":
		return invalidFields(FieldError{
			pe.ColumnName, codeRequired,
			"Поле \"" + pe.ColumnName + "\" не заполнено",
		})

	case "23514":
		return invalidFields(FieldError{
			pe.ColumnName, codeInvalidValue,
			"Поле \"" + pe.ColumnName + "\" заполнено неверно",
		})
	}

	return errInternal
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
