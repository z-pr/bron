// Package service
package service

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/repository"
)

type TokenRevoker interface {
	Revoke(context.Context, string, time.Duration) error
}

type AuthRepository interface {
	GetCredentials(context.Context, string) (domain.UserCredentials, error)

	GetDeletedCredentials(
		context.Context,
		string,
	) (domain.UserCredentials, error)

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

type sessionRotator interface {
	RefreshSession(
		context.Context,
		string,
		string,
	) (uuid.UUID, domain.Role, error)

	RevokeSessionByTokenHash(context.Context, uuid.UUID, string) error
}

var (
	ErrPrincipalWithoutRole = errors.New("principal without role")
	ErrInvalidRefreshToken  = errors.New("invalid refresh token")
)

func refreshSession(
	ctx context.Context,
	sessions sessionRotator,
	refreshSecret string,
	accessSecret string,
	accessTTL time.Duration,
	token string,
) (domain.TokenResponse, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return domain.TokenResponse{}, invalidFields(FieldError{
			Field: "refresh_token",
			Code:  CodeRequired,
		})
	}

	oldRefHash, err := cred.RefreshTokenHash(token, refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	newToken, newRefHash, err := newRefreshTokenPair(refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	id, role, err := sessions.RefreshSession(ctx, oldRefHash, newRefHash)
	if err != nil {
		if errors.Is(err, repository.ErrSessionNotFound) {
			return domain.TokenResponse{}, ErrInvalidRefreshToken
		}
		return domain.TokenResponse{}, err
	}

	if role == "" {
		return domain.TokenResponse{}, ErrPrincipalWithoutRole
	}

	accessToken, err := cred.GenerateToken(id, role, accessTTL, accessSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	return domain.TokenResponse{
		Access:  accessToken,
		Refresh: newToken,
	}, nil
}

func revokeSession(
	ctx context.Context,
	sessions sessionRotator,
	revoker TokenRevoker,
	refreshSecret string,
	accessTTL time.Duration,
	principalID uuid.UUID,
	token, jti string,
) error {
	token = strings.TrimSpace(token)
	if token == "" {
		return invalidFields(FieldError{
			Field: "Refresh-Token",
			Code:  CodeRequired,
		})
	}

	tokenHash, err := cred.RefreshTokenHash(token, refreshSecret)
	if err != nil {
		return err
	}

	if err := sessions.RevokeSessionByTokenHash(
		ctx,
		principalID,
		tokenHash,
	); err != nil {
		return err
	}

	if revoker != nil && jti != "" {
		return revoker.Revoke(ctx, jti, accessTTL)
	}

	return nil
}

func newRefreshTokenPair(secret string) (token, hash string, err error) {
	token, err = cred.RandomToken(20)
	if err != nil {
		return "", "", err
	}

	hash, err = cred.RefreshTokenHash(token, secret)
	if err != nil {
		return "", "", err
	}

	return token, hash, nil
}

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
