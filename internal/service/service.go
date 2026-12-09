// Package service
package service

import (
	"context"
	"errors"
	"net/netip"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type TokenRevoker interface {
	Revoke(context.Context, string, time.Duration) error
}

type AuthRepository interface {
	GetCredentials(context.Context, string) (domain.UserCredentials, error)
	GetDeletedCredentials(context.Context, string) (domain.UserCredentials, error)

	CreateUserWithSession(
		context.Context,
		domain.UserCreateDB,
		string,
		netip.Addr,
	) (uuid.UUID, error)

	CreateSession(context.Context, uuid.UUID, string, netip.Addr) error

	RefreshSession(
		context.Context,
		string,
		string,
	) (uuid.UUID, domain.Role, error)

	RevokeSessionByTokenHash(context.Context, uuid.UUID, string) error
	RestoreUser(context.Context, uuid.UUID, string) error
}

var ErrPrincipalWithoutRole = errors.New("principal without role")

type UserRepository interface {
	GetUserByIDPurge(context.Context, uuid.UUID) (domain.UserSafe, error)
	GetUsers(context.Context, uint64, uint64) ([]domain.UserSafe, error)
	UpdateUserPurge(context.Context, uuid.UUID, domain.UserUpdate) error
	UpdatePasswordAndRevokeSessions(context.Context, uuid.UUID, string) error
	DeleteUserPurge(context.Context, uuid.UUID) error

	GetUserAccount(context.Context, uuid.UUID) (domain.AccountSafe, error)
	TopUpAccountBalanceByUserID(context.Context, uuid.UUID, float64) error
	GetAccountBalanceByUserID(context.Context, uuid.UUID) (float64, error)
	GetAccounts(context.Context, uint64, uint64) ([]domain.Account, error)
	GetTopUp(context.Context, uuid.UUID) (domain.TopUp, error)
	GetUserTopUp(context.Context, uuid.UUID, uuid.UUID) (domain.TopUp, error)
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
