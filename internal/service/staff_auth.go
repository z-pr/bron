package service

import (
	"context"
	"net/netip"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

type StaffCredentialsReader interface {
	GetStaffCredentials(
		context.Context,
		string,
	) (domain.StaffCredentials, error)
}

type StaffSessionRepository interface {
	CreateSession(context.Context, uuid.UUID, string, netip.Addr) error

	RefreshSession(
		context.Context,
		string,
		string,
	) (uuid.UUID, domain.Role, error)

	RevokeSessionByTokenHash(context.Context, uuid.UUID, string) error
}

type StaffAuthService struct {
	staff    StaffCredentialsReader
	sessions StaffSessionRepository
	revoker  TokenRevoker

	accessSecret  string
	refreshSecret string

	accessTTL time.Duration
}

func NewStaffAuthService(
	staff StaffCredentialsReader,
	sessions StaffSessionRepository,
	accessSecret string,
	refreshSecret string,
	accessTTL time.Duration,
	revoker TokenRevoker,
) StaffAuthService {
	return StaffAuthService{
		staff:         staff,
		sessions:      sessions,
		revoker:       revoker,
		accessSecret:  accessSecret,
		refreshSecret: refreshSecret,
		accessTTL:     accessTTL,
	}
}

func (s *StaffAuthService) StaffLogin(
	ctx context.Context,
	ip netip.Addr,
	login, password string,
) (domain.TokenResponse, error) {
	staff, err := s.staff.GetStaffCredentials(ctx, login)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	ok, err := cred.CompareHashAndPassword(staff.PasswordHash, password)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	if !ok {
		return domain.TokenResponse{}, ErrInvalidCredentials
	}

	if staff.Role == "" {
		return domain.TokenResponse{}, ErrPrincipalWithoutRole
	}

	accessToken, err := cred.GenerateToken(
		staff.ID,
		staff.Role,
		s.accessTTL,
		s.accessSecret,
	)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	refreshToken, refHash, err := newRefreshTokenPair(s.refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	if err := s.sessions.CreateSession(ctx, staff.ID, refHash, ip); err != nil {
		return domain.TokenResponse{}, err
	}

	return domain.TokenResponse{
		Access:  accessToken,
		Refresh: refreshToken,
	}, nil
}

func (s *StaffAuthService) Refresh(
	ctx context.Context,
	token string,
) (domain.TokenResponse, error) {
	oldRefHash, err := cred.RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	newToken, newRefHash, err := newRefreshTokenPair(s.refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	id, role, err := s.sessions.RefreshSession(ctx, oldRefHash, newRefHash)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	if role == "" {
		return domain.TokenResponse{}, ErrPrincipalWithoutRole
	}

	accessToken, err := cred.GenerateToken(id, role, s.accessTTL, s.accessSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	return domain.TokenResponse{
		Access:  accessToken,
		Refresh: newToken,
	}, nil
}

func (s *StaffAuthService) RevokeSession(
	ctx context.Context,
	staffID uuid.UUID,
	token, jti string,
) error {
	tokenHash, err := cred.RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return err
	}

	if err := s.sessions.RevokeSessionByTokenHash(ctx, staffID, tokenHash); err != nil {
		return err
	}

	if s.revoker != nil && jti != "" {
		return s.revoker.Revoke(ctx, jti, s.accessTTL)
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
