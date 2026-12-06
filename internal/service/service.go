// Package service
package service

import (
	"context"
	"errors"
	"net/netip"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

// AuthRepository is the slice of storage AuthService needs: credentials and
// session lifetime. It deliberately does not include the profile reads and
// writes, so a change to the user profile surface cannot break sign-in.
type AuthRepository interface {
	GetCredentials(context.Context, string) (domain.UserCredentials, error)

	CreateUserWithSession(
		context.Context,
		domain.UserCreateDB,
		string,
		netip.Addr,
	) (uuid.UUID, error)

	CreateSession(context.Context, uuid.UUID, string, netip.Addr) error

	// RefreshSession returns the role alongside the owner: a rotated session can
	// belong to an employee, and its new access token must say so.
	RefreshSession(
		context.Context,
		string,
		string,
	) (uuid.UUID, domain.Role, error)

	RevokeSessionByTokenHash(context.Context, uuid.UUID, string) error
}

// ErrPrincipalWithoutRole is a consistency failure rather than a client error: a
// session owner that resolves to no role means the principals mirror is broken.
var ErrPrincipalWithoutRole = errors.New("principal without role")

// UserRepository is the slice of storage UserService needs. Every read here is
// a *Purge variant on purpose: a soft-deleted account must not answer.
type UserRepository interface {
	GetUserByIDPurge(context.Context, uuid.UUID) (domain.UserSafe, error)
	GetUsers(context.Context, uint64, uint64) ([]domain.UserSafe, error)
	UpdateUserPurge(context.Context, uuid.UUID, domain.UserUpdate) error
	UpdatePasswordAndRevokeSessions(context.Context, uuid.UUID, string) error
	DeleteUserPurge(context.Context, uuid.UUID) error

	GetAccountBalanceByUserID(context.Context, uuid.UUID) (float64, error)
	GetAccounts(context.Context, uint64, uint64) ([]domain.Account, error)
	GetTopUp(context.Context, uuid.UUID) (domain.TopUp, error)
	GetTopUpsByUserID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.TopUp, error)
	GetTopUpsByAccountID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.TopUp, error)

	GetSessionSafe(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (domain.SessionSafe, error)
	GetUserSessionsPurge(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.SessionList, error)
}
