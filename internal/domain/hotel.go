package domain

import (
	"time"
	"uuid"
)

type HotelStatus string

const (
	HotelActive      HotelStatus = "active"
	HotelUnavailable HotelStatus = "unavailable"
	HotelArchived    HotelStatus = "archived"
)

var HotelStatusesAll = []HotelStatus{
	HotelActive,
	HotelUnavailable,
	HotelArchived,
}

type RoomStatus string

const (
	RoomActive      RoomStatus = "active"
	RoomUnavailable RoomStatus = "unavailable"
	RoomArchived    RoomStatus = "archived"
)

var RoomStatusesAll = []RoomStatus{
	RoomActive,
	RoomUnavailable,
	RoomArchived,
}

type HotelContactKind string

const (
	HotelContactPhone  HotelContactKind = "phone"
	HotelContactEmail  HotelContactKind = "email"
	HotelContactWebURL HotelContactKind = "weburl"
)

type Hotel struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	CreatedBy *uuid.UUID `json:"created_by,omitempty"`

	Status HotelStatus `json:"status"`

	Name    string `json:"name"`
	Country string `json:"country"`
	City    string `json:"city"`
	Address string `json:"address"`

	ID uuid.UUID `json:"id"`
}

type HotelCreate struct {
	Name      string
	Country   string
	City      string
	Address   string
	CreatedBy uuid.UUID
}

type HotelUpdate struct {
	Name    *string `json:"name"`
	Country *string `json:"country"`
	City    *string `json:"city"`
	Address *string `json:"address"`
}

type HotelFilter struct {
	Country  *string
	City     *string
	Statuses []HotelStatus
}

type HotelContact struct {
	CreatedAt time.Time `json:"created_at"`

	CreatedBy *uuid.UUID `json:"created_by,omitempty"`

	Kind  HotelContactKind `json:"kind"`
	Value string           `json:"value"`

	ID      uuid.UUID `json:"id"`
	HotelID uuid.UUID `json:"hotel_id"`
}

type HotelContactCreate struct {
	Kind      HotelContactKind
	Value     string
	HotelID   uuid.UUID
	CreatedBy uuid.UUID
}

type HotelRoomClass struct {
	CreatedAt time.Time `json:"created_at"`

	CreatedBy *uuid.UUID `json:"created_by,omitempty"`

	Name string `json:"name"`

	ID      uuid.UUID `json:"id"`
	HotelID uuid.UUID `json:"hotel_id"`
}

type HotelRoom struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	CreatedBy *uuid.UUID `json:"created_by,omitempty"`

	Status RoomStatus `json:"status"`

	Name string `json:"name"`

	NightPrice float64 `json:"night_price"`
	MaxPersons int16   `json:"max_persons"`

	ID      uuid.UUID `json:"id"`
	HotelID uuid.UUID `json:"hotel_id"`
	ClassID uuid.UUID `json:"class_id"`
}

type HotelRoomCreate struct {
	Name       string
	NightPrice float64
	MaxPersons int16
	HotelID    uuid.UUID
	ClassID    uuid.UUID
	CreatedBy  uuid.UUID
}

type HotelRoomUpdate struct {
	ClassID    *uuid.UUID `json:"class_id"`
	Name       *string    `json:"name"`
	MaxPersons *int16     `json:"max_persons"`
	NightPrice *float64   `json:"night_price"`
}

type HotelRoomFilter struct {
	ClassID    *uuid.UUID
	MinPersons *int16
	MinPrice   *float64
	MaxPrice   *float64
	Statuses   []RoomStatus
}
