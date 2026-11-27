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
