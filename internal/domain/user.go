package domain

import (
	"time"
	"uuid"
)

const (
	UserRole    = "user"
	ManagerRole = "manager"
	AdminRole   = "admin"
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

type UserIdPasswordHash struct {
	PasswordHash string

	Id uuid.UUID
}

type UserLoginRequest struct {
	Unq      string
	Password string

	Kind uint8
}

type UserRegisterRequest struct {
	Name     string
	Email    string
	Phone    string
	Password string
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
