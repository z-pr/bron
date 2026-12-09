// Package repository
package repository

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrUserNotFound    = errors.New("user not found")
	ErrSessionNotFound = errors.New("session not found")
	ErrAccountNotFound = errors.New("account not found")
	ErrTopUpNotFound   = errors.New("top up not found")

	ErrStaffNotFound = errors.New("staff not found")

	ErrActivationLinkNotFound = errors.New("activation link not found")

	ErrStaffNotActivatedOrNotFound = errors.New(
		"staff not activated or not found",
	)

	ErrStaffNotBlockedOrNotFound = errors.New("staff not blocked or not found")

	ErrStaffNotPendingOrNotFound = errors.New(
		"staff not pending or not found",
	)

	ErrActivationLinkExpiredOrActivated = errors.New(
		"activation link expired or activated",
	)

	ErrActivationLinkAlreadyExists = errors.New(
		"active activation link already exists",
	)

	ErrActivationLinkCannotRenew = errors.New(
		"activation link cannot be renewed",
	)

	ErrHotelNotFound          = errors.New("hotel not found")
	ErrHotelContactNotFound   = errors.New("hotel contact not found")
	ErrHotelRoomClassNotFound = errors.New("hotel room class not found")
	ErrHotelRoomNotFound      = errors.New("hotel room not found")

	ErrStaffActivityNotFound = errors.New("staff activity not found")

	ErrBookingNotFound       = errors.New("booking not found")
	ErrBookingCannotCancel   = errors.New("booking cannot be cancelled")
	ErrBookingCannotComplete = errors.New("booking cannot be completed")
	ErrHotelRoomUnavailable  = errors.New("hotel room unavailable")
	ErrGuestsExceedCapacity  = errors.New("guests exceed room capacity")
	ErrInsufficientFunds     = errors.New("insufficient funds")
	ErrRoomAlreadyBooked     = errors.New("room already booked")
	ErrInvalidBookingDates   = errors.New("invalid booking dates")

	ErrRefundNotFound = errors.New("refund not found")
)

const purgeDelay = 15 * 24 * time.Hour

func mapErr(err error, notFound error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}

	return err
}
