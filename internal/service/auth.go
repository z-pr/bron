package service

import (
	"context"
	"errors"
	"net/netip"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type AuthService struct {
	r       AuthRepository
	revoker TokenRevoker

	accessSecret  string
	refreshSecret string

	accessTTL time.Duration
}

func NewAuthService(
	r AuthRepository,
	accessSecret string,
	refreshSecret string,
	accessTTL time.Duration,
	revoker TokenRevoker,
) AuthService {
	return AuthService{
		r:             r,
		revoker:       revoker,
		accessSecret:  accessSecret,
		refreshSecret: refreshSecret,
		accessTTL:     accessTTL,
	}
}

func (s *AuthService) Login(
	ctx context.Context,
	ip netip.Addr,
	u domain.UserLoginRequest,
) (domain.TokenResponse, error) {
	user, err := s.r.GetCredentials(ctx, u.Unq)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	ok, err := cred.CompareHashAndPassword(user.PasswordHash, u.Password)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	if !ok {
		return domain.TokenResponse{}, ErrInvalidCredentials
	}

	accessToken, err := cred.GenerateToken(user.ID, domain.RoleUser, s.accessTTL, s.accessSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	refreshToken, refHash, err := s.newRefreshToken()
	if err != nil {
		return domain.TokenResponse{}, err
	}

	if err := s.r.CreateSession(ctx, user.ID, refHash, ip); err != nil {
		return domain.TokenResponse{}, err
	}

	return domain.TokenResponse{
		Access:  accessToken,
		Refresh: refreshToken,
	}, nil
}

func (s *AuthService) Register(
	ctx context.Context,
	ip netip.Addr,
	u domain.UserRegisterRequest,
) (domain.TokenResponse, error) {
	passHash, err := cred.GenerateHash(u.Password, &cred.DefaultParams)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	refreshToken, refHash, err := s.newRefreshToken()
	if err != nil {
		return domain.TokenResponse{}, err
	}

	uc := domain.UserCreateDB{
		Email:        u.Email,
		Phone:        u.Phone,
		PasswordHash: string(passHash),
		Name:         u.Name,
	}

	userID, err := s.r.CreateUserWithSession(ctx, uc, refHash, ip)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	accessToken, err := cred.GenerateToken(userID, domain.RoleUser, s.accessTTL, s.accessSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	return domain.TokenResponse{
		Access:  accessToken,
		Refresh: refreshToken,
	}, nil
}

func (s *AuthService) Refresh(
	ctx context.Context,
	token string,
) (domain.TokenResponse, error) {
	oldRefHash, err := cred.RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	newToken, newRefHash, err := s.newRefreshToken()
	if err != nil {
		return domain.TokenResponse{}, err
	}

	id, role, err := s.r.RefreshSession(ctx, oldRefHash, newRefHash)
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

func (s *AuthService) RevokeSession(
	ctx context.Context,
	userID uuid.UUID,
	token, jti string,
) error {
	tokenHash, err := cred.RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return err
	}

	if err := s.r.RevokeSessionByTokenHash(ctx, userID, tokenHash); err != nil {
		return err
	}

	if s.revoker != nil && jti != "" {
		return s.revoker.Revoke(ctx, jti, s.accessTTL)
	}

	return nil
}

func (s *AuthService) Restore(
	ctx context.Context,
	u domain.UserRestoreRequest,
) error {
	user, err := s.r.GetDeletedCredentials(ctx, u.Unq)
	if err != nil {
		return err
	}

	ok, err := cred.CompareHashAndPassword(user.PasswordHash, u.Password)
	if err != nil {
		return err
	}

	if !ok {
		return ErrInvalidCredentials
	}

	passHash, err := cred.GenerateHash(u.NewPassword, &cred.DefaultParams)
	if err != nil {
		return err
	}

	return s.r.RestoreUser(ctx, user.ID, string(passHash))
}

func (s *AuthService) newRefreshToken() (token, hash string, err error) {
	token, err = cred.RandomToken(20)
	if err != nil {
		return "", "", err
	}

	hash, err = cred.RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return "", "", err
	}

	return token, hash, nil
}
