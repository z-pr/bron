package domain

import (
	"time"
	"uuid"
)

type Role string

const (
	RoleUser    Role = "user"
	RoleManager Role = "manager"
	RoleAdmin   Role = "admin"
)

type StaffSafe struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Login    Null[string] `json:"login"`
	LastName Null[string] `json:"last_name"`

	Status StaffKind `json:"status"`

	FirstName string `json:"first_name"`

	ID uuid.UUID `json:"id"`
}

type StaffKind string

var StaffAll = []StaffKind{StaffPending, StaffActivated, StaffBlocked}

const (
	StaffPending   StaffKind = "pending"
	StaffActivated StaffKind = "activated"
	StaffBlocked   StaffKind = "blocked"
)

type StaffCreate struct {
	Login        string
	FirstName    string
	LastName     Null[string]
	PasswordHash string
}

type StaffCredentials struct {
	PasswordHash string

	Role Role

	ID uuid.UUID
}
