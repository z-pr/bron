package domain

import (
	"net/netip"
	"time"
	"uuid"
)

type SessionSafe struct {
	CreatedAt time.Time
	ExpiresAt time.Time

	IP netip.Addr

	ID          uuid.UUID
	PrincipalID uuid.UUID
}

type SessionList struct {
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`

	IP netip.Addr `json:"ip"`

	ID uuid.UUID `json:"id"`
}
