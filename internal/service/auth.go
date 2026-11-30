package service

import (
	"context"
	"errors"
	"time"
	"unsafe"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type TokenResponse struct {
	Access  string
	Refresh string
}

type AuthService struct {
	r UserRepository

	accessSecret, refreshSecret string
}

func NewAuthService(
	r UserRepository,
	accessSecret, refreshSecret string,
) AuthService {
	return AuthService{r, accessSecret, refreshSecret}
}

func (s *AuthService) Login(
	ctx context.Context,
	u domain.UserLoginRequest,
) (TokenResponse, error) {
	var user domain.UserCredentials
	var err error

	switch u.Kind {
	case kindEmail:
		user, err = s.r.GetCredentialsByEmail(ctx, u.Unq)
	case kindPhone:
		user, err = s.r.GetCredentialsByPhone(ctx, u.Unq)
	}

	if err != nil {
		return TokenResponse{}, err
	}

	ok, err := cred.CompareHashAndPassword(user.PasswordHash, u.Password)
	if err != nil {
		return TokenResponse{}, err
	}

	if !ok {
		return TokenResponse{}, ErrInvalidCredentials
	}

	accessToken, err := cred.GenerateToken(
		user.ID,
		user.Role,
		time.Minute*15,
		s.accessSecret,
	)
	if err != nil {
		return TokenResponse{}, err
	}

	refreshToken, err := cred.RandomToken(20)
	if err != nil {
		return TokenResponse{}, err
	}

	refHash, err := cred.RefreshTokenHash(refreshToken, s.refreshSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	err = s.r.CreateSession(
		ctx,
		user.ID,
		refHash,
	)
	if err != nil {
		return TokenResponse{}, err
	}

	return TokenResponse{
		Access:  accessToken,
		Refresh: refreshToken,
	}, nil
}

func (s *AuthService) Register(
	ctx context.Context,
	u domain.UserRegisterRequest,
) (TokenResponse, error) {
	refreshToken, err := cred.RandomToken(20)
	if err != nil {
		return TokenResponse{}, err
	}

	refHash, err := cred.RefreshTokenHash(refreshToken, s.refreshSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	ph, err := cred.GenerateHash(u.Password, &cred.DefaultParams)
	if err != nil {
		return TokenResponse{}, err
	}

	uc := domain.UserCreateDB{
		Email:        u.Email,
		Phone:        u.Phone,
		PasswordHash: unsafe.String(unsafe.SliceData(ph), len(ph)),
		Role:         domain.UserRole,
		Name:         u.Name,
	}

	userID, err := s.r.CreateUserWithSession(ctx, uc, refHash)
	if err != nil {
		return TokenResponse{}, err
	}

	accessToken, err := cred.GenerateToken(
		userID,
		domain.UserRole,
		time.Minute*15,
		s.accessSecret,
	)
	if err != nil {
		return TokenResponse{}, err
	}

	return TokenResponse{
		Access:  accessToken,
		Refresh: refreshToken,
	}, nil
}

func (s *AuthService) Refresh(
	ctx context.Context,
	token string,
) (TokenResponse, error) {
	oldRefHash, err := cred.RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	newToken, err := cred.RandomToken(20)
	if err != nil {
		return TokenResponse{}, err
	}

	newRefHash, err := cred.RefreshTokenHash(newToken, s.refreshSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	owner, err := s.r.RefreshSession(ctx, oldRefHash, newRefHash)
	if err != nil {
		return TokenResponse{}, err
	}

	accessToken, err := cred.GenerateToken(
		owner.ID,
		owner.Role,
		time.Minute*15,
		s.accessSecret,
	)
	if err != nil {
		return TokenResponse{}, err
	}

	return TokenResponse{
		Access:  accessToken,
		Refresh: newToken,
	}, nil
}

func (s *AuthService) RevokeSession(
	ctx context.Context,
	sessID, userID uuid.UUID,
) error {
	return s.r.RevokeSession(ctx, sessID, userID)
}
