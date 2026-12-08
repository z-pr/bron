package domain

import (
	"encoding/json/jsontext"
	"time"
	"uuid"
)

type StaffActivityAction string

const (
	ActivityCreate       StaffActivityAction = "create"
	ActivityUpdate       StaffActivityAction = "update"
	ActivityDelete       StaffActivityAction = "delete"
	ActivityStatusChange StaffActivityAction = "status_change"
)

var StaffActivityActionsAll = []StaffActivityAction{
	ActivityCreate,
	ActivityUpdate,
	ActivityDelete,
	ActivityStatusChange,
}

type StaffActivityEntityType string

const (
	EntityHotel          StaffActivityEntityType = "hotel"
	EntityHotelContact   StaffActivityEntityType = "hotel_contact"
	EntityHotelRoomClass StaffActivityEntityType = "hotel_room_class"
	EntityHotelRoom      StaffActivityEntityType = "hotel_room"
)

var StaffActivityEntityTypesAll = []StaffActivityEntityType{
	EntityHotel,
	EntityHotelContact,
	EntityHotelRoomClass,
	EntityHotelRoom,
}

type StaffActivity struct {
	CreatedAt  time.Time               `json:"created_at"`
	Details    jsontext.Value          `json:"details"`
	Action     StaffActivityAction     `json:"action"`
	EntityType StaffActivityEntityType `json:"entity_type"`
	ID         uuid.UUID               `json:"id"`
	StaffID    uuid.UUID               `json:"staff_id"`
	EntityID   uuid.UUID               `json:"entity_id"`
}

type StaffActivityCreate struct {
	Details    any
	Action     StaffActivityAction
	EntityType StaffActivityEntityType
	StaffID    uuid.UUID
	EntityID   uuid.UUID
}

type StaffActivityFilter struct {
	StaffID    Null[uuid.UUID]
	EntityType Null[StaffActivityEntityType]
	EntityID   Null[uuid.UUID]
	Actions    []StaffActivityAction
}

type HotelCreateDetails struct {
	Name    string `json:"name"`
	Country string `json:"country"`
	City    string `json:"city"`
	Address string `json:"address"`
}

type HotelUpdateDetails struct {
	Name    Null[string] `json:"name,omitzero"`
	Country Null[string] `json:"country,omitzero"`
	City    Null[string] `json:"city,omitzero"`
	Address Null[string] `json:"address,omitzero"`
}

type HotelStatusDetails struct {
	Status HotelStatus `json:"status"`
}

type HotelContactCreateDetails struct {
	Kind    HotelContactKind `json:"kind"`
	Value   string           `json:"value"`
	HotelID uuid.UUID        `json:"hotel_id"`
}

type HotelContactDeleteDetails struct {
	HotelID uuid.UUID `json:"hotel_id"`
}

type HotelRoomClassCreateDetails struct {
	Name    string    `json:"name"`
	HotelID uuid.UUID `json:"hotel_id"`
}

type HotelRoomClassDeleteDetails struct {
	HotelID uuid.UUID `json:"hotel_id"`
}

type HotelRoomCreateDetails struct {
	Name       string    `json:"name"`
	NightPrice float64   `json:"night_price"`
	MaxPersons int16     `json:"max_persons"`
	HotelID    uuid.UUID `json:"hotel_id"`
	ClassID    uuid.UUID `json:"class_id"`
}

type HotelRoomUpdateDetails struct {
	ClassID    Null[uuid.UUID] `json:"class_id,omitzero"`
	Name       Null[string]    `json:"name,omitzero"`
	MaxPersons Null[int16]     `json:"max_persons,omitzero"`
	NightPrice Null[float64]   `json:"night_price,omitzero"`
	HotelID    uuid.UUID       `json:"hotel_id"`
}

type HotelRoomStatusDetails struct {
	Status  RoomStatus `json:"status"`
	HotelID uuid.UUID  `json:"hotel_id"`
}
