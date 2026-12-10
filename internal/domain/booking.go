package domain

import (
	"time"
	"uuid"

	"github.com/z-pr/bron/pkg/xtime"
)

type BookingKind string

const (
	BookingHotel BookingKind = "hotel"
)

var BookingKindsAll = []BookingKind{BookingHotel}

type BookingStatus string

const (
	BookingConfirmed BookingStatus = "confirmed"
	BookingCancelled BookingStatus = "cancelled"
	BookingCompleted BookingStatus = "completed"
)

var BookingStatusesAll = []BookingStatus{
	BookingConfirmed,
	BookingCancelled,
	BookingCompleted,
}

type Booking struct {
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	CancelledAt Null[time.Time] `json:"cancelled_at,omitzero"`

	Kind   BookingKind   `json:"kind"`
	Status BookingStatus `json:"status"`

	TotalPrice float64 `json:"total_price"`
	ServiceFee float64 `json:"service_fee"`

	ID     uuid.UUID `json:"id"`
	UserID uuid.UUID `json:"user_id"`
}

type HotelBooking struct {
	CheckIn  xtime.Date `json:"check_in"`
	CheckOut xtime.Date `json:"check_out"`

	Booking

	NightPrice float64 `json:"night_price"`

	Guests int16 `json:"guests"`

	HotelID uuid.UUID `json:"hotel_id"`
	RoomID  uuid.UUID `json:"room_id"`
}

type HotelBookingCreate struct {
	CheckIn  xtime.Date
	CheckOut xtime.Date

	Guests int16

	UserID uuid.UUID
	RoomID uuid.UUID
}

type BookingFilter struct {
	Kinds    []BookingKind
	Statuses []BookingStatus
}
