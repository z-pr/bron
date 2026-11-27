package domain

import (
	"time"
	"uuid"
)

type User struct {
	Email        string
	Phone        string
	PasswordHash string
	Role         string
	Name         string

	CreatedAt time.Time
	UpdatedAt time.Time

	Id uuid.UUID
}

type UserCreate struct {
	Email        string
	Phone        string
	PasswordHash string
	Role         string
	Name         string
}

type UserUpdate struct {
	Email string
	Phone string
	Role  string
	Name  string
}
