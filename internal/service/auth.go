package service

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unsafe"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type AuthService struct {
	r UserRepository

	accessSecret  string
	refreshSecret string

	accessTTL time.Duration
}

func NewAuthService(
	r UserRepository,
	accessSecret string,
	refreshSecret string,
	accessTTL time.Duration,
) AuthService {
	return AuthService{r, accessSecret, refreshSecret, accessTTL}
}

func (s *AuthService) Login(
	ctx context.Context,
	u domain.UserLoginRequest,
) (domain.TokenResponse, error) {
	var user domain.UserCredentials
	var err error

	kind, unq, err := classifyLogin(u.Unq)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	switch kind {
	case kindEmail:
		user, err = s.r.GetCredentialsByEmail(ctx, unq)
	case kindPhone:
		user, err = s.r.GetCredentialsByPhone(ctx, unq)
	}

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

	accessToken, err := cred.GenerateToken(
		user.ID,
		s.accessTTL,
		s.accessSecret,
	)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	refreshToken, err := cred.RandomToken(20)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	refHash, err := cred.RefreshTokenHash(refreshToken, s.refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	err = s.r.CreateSession(
		ctx,
		user.ID,
		refHash,
	)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	return domain.TokenResponse{
		Access:  accessToken,
		Refresh: refreshToken,
	}, nil
}

func (s *AuthService) Register(
	ctx context.Context,
	u domain.UserRegisterRequest,
) (domain.TokenResponse, error) {
	refreshToken, err := cred.RandomToken(20)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	refHash, err := cred.RefreshTokenHash(refreshToken, s.refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	ph, err := cred.GenerateHash(u.Password, &cred.DefaultParams)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	email, err := canonicalizeEmail(u.Email)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	phone, err := canonicalizePhone(u.Phone)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	uc := domain.UserCreateDB{
		Email:        email,
		Phone:        phone,
		PasswordHash: unsafe.String(unsafe.SliceData(ph), len(ph)),
		Name:         u.Name,
	}

	userID, err := s.r.CreateUserWithSession(ctx, uc, refHash)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	accessToken, err := cred.GenerateToken(
		userID,
		s.accessTTL,
		s.accessSecret,
	)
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

	newToken, err := cred.RandomToken(20)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	newRefHash, err := cred.RefreshTokenHash(newToken, s.refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	id, err := s.r.RefreshSession(ctx, oldRefHash, newRefHash)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	accessToken, err := cred.GenerateToken(
		id,
		s.accessTTL,
		s.accessSecret,
	)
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
	userID, token string,
) error {
	uID, err := uuid.Parse(userID)
	if err != nil {
		return fmt.Errorf("cannot parse UUID: %s", err)
	}

	tokenHash, err := cred.RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return err
	}

	return s.r.RevokeSessionByTokenHash(ctx, uID, tokenHash)
}
