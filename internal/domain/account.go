package domain

import (
	"time"
	"uuid"
)

type Account struct {
	ID     uuid.UUID `json:"id"`
	UserID uuid.UUID `json:"user_id"`

	Balance float64 `json:"balance"`
}

type AccountSafe struct {
	Balance float64   `json:"balance"`
	ID      uuid.UUID `json:"id"`
}

type TopUp struct {
	CreatedAt time.Time `json:"created_at"`

	ID        uuid.UUID `json:"id"`
	AccountID uuid.UUID `json:"account_id"`

	Amount float64 `json:"amount"`
}

type Refund struct {
	CreatedAt time.Time `json:"created_at"`
	Amount    float64   `json:"amount"`
	ID        uuid.UUID `json:"id"`
	BookingID uuid.UUID `json:"booking_id"`
	AccountID uuid.UUID `json:"account_id"`
}
