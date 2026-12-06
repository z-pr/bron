package domain

import (
	"net/netip"
	"time"
	"uuid"
)

// SessionSafe is what a session read exposes. There is deliberately no variant
// carrying token_hash: a hash is a credential, and no handler needs it back.
//
// PrincipalID names the owner, which is a row in users or in staff — see
// internal/storage/migrations/00002_staff.sql.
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
