package domain

import (
	"time"
	"uuid"
)

type Account struct {
	Id     uuid.UUID
	UserId uuid.UUID

	Balance float64
}

type TopUp struct {
	CreatedAt time.Time

	Id        uuid.UUID
	AccountId uuid.UUID

	Amount float64
}
