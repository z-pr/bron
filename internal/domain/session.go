package domain

import (
	"time"
	"uuid"
)

type Session struct {
	TokenHash []byte

	CreatedAt time.Time
	ExpiresAt time.Time

	Id     uuid.UUID
	UserId uuid.UUID
}

type SessionSafe struct {
	CreatedAt time.Time
	ExpiresAt time.Time

	Id     uuid.UUID
	UserId uuid.UUID
}

type SessionList struct {
	CreatedAt time.Time
	ExpiresAt time.Time

	Id uuid.UUID
}
