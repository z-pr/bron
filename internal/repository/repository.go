// Package repository
package repository

import (
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrUserNotFound    = errors.New("user not found")
	ErrSessionNotFound = errors.New("session not found")
	ErrAccountNotFound = errors.New("account not found")
	ErrTopUpNotFound   = errors.New("top up not found")

	// ErrStaffNotFound is raised while bootstrapping the admin account, where a
	// missing row is the normal path rather than an error to report.
	ErrStaffNotFound = errors.New("staff not found")

	ErrActivationLinkNotFound = errors.New("activation link not found")

	ErrStaffNotActivatedOrNotFound = errors.New(
		"staff not activated or not found",
	)

	ErrStaffNotBlockedOrNotFound = errors.New("staff not blocked or not found")

	ErrStaffNotPendingOrNotFound = errors.New(
		"staff not pending or not found",
	)

	ErrActivationLinkExpiredOrActivated = errors.New(
		"activation link expired or activated",
	)

	ErrActivationLinkAlreadyExists = errors.New(
		"active activation link already exists",
	)

	ErrActivationLinkCannotRenew = errors.New(
		"activation link cannot be renewed",
	)
)

// Pagination bounds for the list queries, whose limit and offset arrive from a
// request. Both are also SQL bigint parameters, so a uint64 above MaxInt64
// cannot be encoded at all, and an unclamped make() capacity panics.
const (
	maxPageCap    = 100
	maxPageOffset = 1 << 24
)

const purgeDelay = 15 * 24 * time.Hour

func mapErr(err error, notFound error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}
	return err
}
