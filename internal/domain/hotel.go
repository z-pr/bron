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

	Status HotelStatus `json:"status"`

	Name    string `json:"name"`
	Country string `json:"country"`
	City    string `json:"city"`
	Address string `json:"address"`

	CreatedBy Null[uuid.UUID] `json:"created_by,omitzero"`

	ID uuid.UUID `json:"id"`
}

type HotelCreate struct {
	Name    string
	Country string
	City    string
	Address string

	CreatedBy uuid.UUID
}

type HotelUpdate struct {
	Name    Null[string] `json:"name"`
	Country Null[string] `json:"country"`
	City    Null[string] `json:"city"`
	Address Null[string] `json:"address"`
}

type HotelFilter struct {
	Country  Null[string]
	City     Null[string]
	Statuses []HotelStatus
}

type HotelContact struct {
	CreatedAt time.Time `json:"created_at"`

	Kind HotelContactKind `json:"kind"`

	Value string `json:"value"`

	CreatedBy Null[uuid.UUID] `json:"created_by,omitzero"`

	ID      uuid.UUID `json:"id"`
	HotelID uuid.UUID `json:"hotel_id"`
}

type HotelContactCreate struct {
	Kind HotelContactKind

	Value string

	HotelID   uuid.UUID
	CreatedBy uuid.UUID
}

type HotelRoomClass struct {
	CreatedAt time.Time `json:"created_at"`

	Name string `json:"name"`

	CreatedBy Null[uuid.UUID] `json:"created_by,omitzero"`

	ID      uuid.UUID `json:"id"`
	HotelID uuid.UUID `json:"hotel_id"`
}

type HotelRoom struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Status RoomStatus `json:"status"`

	Name       string  `json:"name"`
	NightPrice float64 `json:"night_price"`
	MaxPersons int16   `json:"max_persons"`

	CreatedBy Null[uuid.UUID] `json:"created_by,omitzero"`

	ID      uuid.UUID `json:"id"`
	HotelID uuid.UUID `json:"hotel_id"`
	ClassID uuid.UUID `json:"class_id"`
}

type HotelRoomCreate struct {
	Name       string
	NightPrice float64
	MaxPersons int16

	HotelID   uuid.UUID
	ClassID   uuid.UUID
	CreatedBy uuid.UUID
}

type HotelRoomUpdate struct {
	Name       Null[string]    `json:"name"`
	NightPrice Null[float64]   `json:"night_price"`
	MaxPersons Null[int16]     `json:"max_persons"`
	ClassID    Null[uuid.UUID] `json:"class_id"`
}

type HotelRoomFilter struct {
	Statuses []RoomStatus

	MinPrice   Null[float64]
	MaxPrice   Null[float64]
	MinPersons Null[int16]
	ClassID    Null[uuid.UUID]
}
