// Package domain
package domain

import (
	"time"
	"uuid"
)

type TokenResponse struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

type User struct {
	CreatedAt time.Time
	UpdatedAt time.Time

	Email        string
	Phone        string
	PasswordHash string
	Name         string

	ID uuid.UUID
}

type UserSafe struct {
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt Null[time.Time] `json:"updated_at"`
	PurgeAt   Null[time.Time] `json:"purge_at,omitzero"`

	Email string `json:"email"`
	Phone string `json:"phone_number"`
	Name  string `json:"name"`

	ID uuid.UUID `json:"id"`
}

type UserCredentials struct {
	PasswordHash string

	ID uuid.UUID
}

type UserLoginRequest struct {
	Unq      string `json:"unq" validate:"identifier"`
	Password string `json:"password" validate:"password"`
}

type UserRegisterRequest struct {
	Name     string `json:"name" validate:"name"`
	Email    string `json:"email" validate:"email"`
	Phone    string `json:"phone_number" validate:"phone"`
	Password string `json:"password" validate:"password"`
}

type UserRefreshRequest struct {
	Refresh string `json:"refresh_token" validate:"required"`
}

type UserCreateDB struct {
	Email        string
	Phone        string
	PasswordHash string
	Name         string
}

type UserUpdatePassword struct {
	NewPassword string `json:"new_password" validate:"password"`
}

type UserUpdate struct {
	Email Null[string] `json:"email" validate:"email"`
	Phone Null[string] `json:"phone_number" validate:"phone"`
	Name  Null[string] `json:"name" validate:"name"`
}

type UserRestoreRequest struct {
	Unq         string `json:"unq" validate:"identifier"`
	Password    string `json:"password" validate:"password"`
	NewPassword string `json:"new_password" validate:"password"`
}
