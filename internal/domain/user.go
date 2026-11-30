// Package domain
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
	CreatedAt time.Time
	UpdatedAt time.Time

	Email        string
	Phone        string
	PasswordHash string
	Role         string
	Name         string

	ID uuid.UUID
}

type UserSafe struct {
	CreatedAt time.Time
	UpdatedAt time.Time

	Email string
	Phone string
	Name  string

	ID uuid.UUID
}

type UserCredentials struct {
	Role         string
	PasswordHash string

	ID uuid.UUID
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

type UserCreateDB struct {
	Email        string
	Phone        string
	PasswordHash string
	Role         string
	Name         string
}

type UserUpdate struct {
	Email string
	Phone string
	Name  string
}
