package service

import (
	"context"
	"errors"
	"net/netip"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/repository"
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
	var fields []FieldError

	normLogin, fe := validLogin(login)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if fe := validPassword("password", password); fe != nil {
		fields = append(fields, *fe)
	}

	if len(fields) > 0 {
		return domain.TokenResponse{}, invalidFields(fields...)
	}

	staff, err := s.staff.GetStaffCredentials(ctx, normLogin)
	if err != nil {
		if errors.Is(err, repository.ErrStaffNotFound) {
			return domain.TokenResponse{}, ErrInvalidCredentials
		}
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
	return refreshSession(
		ctx,
		s.sessions,
		s.refreshSecret,
		s.accessSecret,
		s.accessTTL,
		token,
	)
}

func (s *StaffAuthService) RevokeSession(
	ctx context.Context,
	staffID uuid.UUID,
	token, jti string,
) error {
	return revokeSession(
		ctx,
		s.sessions,
		s.revoker,
		s.refreshSecret,
		s.accessTTL,
		staffID,
		token,
		jti,
	)
}
