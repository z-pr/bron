package domain

import (
	"time"
	"uuid"
)

type ActivationLinkStatus string

var ActivationLinkAll = []ActivationLinkStatus{
	ActivationLinkPending,
	ActivationLinkActivated,
	ActivationLinkRevoked,
}

const (
	ActivationLinkPending   ActivationLinkStatus = "pending"
	ActivationLinkActivated ActivationLinkStatus = "activated"
	ActivationLinkRevoked   ActivationLinkStatus = "revoked"
)

type ActivationLink struct {
	CreatedAt   time.Time       `json:"created_at"`
	ExpiresAt   time.Time       `json:"expires_at"`
	ActivatedAt Null[time.Time] `json:"activated_at,omitzero"`
	RevokedAt   Null[time.Time] `json:"revoked_at,omitzero"`

	Status ActivationLinkStatus `json:"status"`

	StaffID uuid.UUID `json:"staff_id"`
	ID      uuid.UUID `json:"id"`
}

type ActivationLinkCreated struct {
	Secret string    `json:"secret"`
	LinkID uuid.UUID `json:"link_id"`
}
