package domain

import (
	"time"
	"uuid"
)

type Session struct {
	CreatedAt time.Time
	ExpiresAt time.Time

	TokenHash []byte

	ID     uuid.UUID
	UserID uuid.UUID
}

type SessionSafe struct {
	CreatedAt time.Time
	ExpiresAt time.Time

	ID     uuid.UUID
	UserID uuid.UUID
}

type SessionList struct {
	CreatedAt time.Time
	ExpiresAt time.Time

	ID uuid.UUID
}
