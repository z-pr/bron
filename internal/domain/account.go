package domain

import (
	"time"
	"uuid"
)

type Account struct {
	ID     uuid.UUID
	UserID uuid.UUID

	Balance float64
}

type TopUp struct {
	CreatedAt time.Time

	ID        uuid.UUID
	AccountID uuid.UUID

	Amount float64
}
