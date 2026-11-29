package service

import (
	"context"
	"errors"
	"time"
	"unsafe"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

var ErrWrongLoginFormat = errors.New(
	"login must be either phone number either email",
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type TokenResponse struct {
	Access, Refresh string
}

type UserRepository interface {
	GetIdPasswordHashByEmail(
		context.Context,
		string,
	) (domain.UserIdPasswordHash, error)

	GetIdPasswordHashByPhone(
		context.Context,
		string,
	) (domain.UserIdPasswordHash, error)

	CreateUserWithSession(
		context.Context,
		domain.UserCreate,
		string,
	) (uuid.UUID, error)

	CreateSession(context.Context, uuid.UUID, string) error
	RefreshSession(context.Context, string, string) (uuid.UUID, error)
	RevokeSession(context.Context, uuid.UUID, uuid.UUID) error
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
	var user domain.UserIdPasswordHash
	var err error

	switch u.Kind {
	case kindEmail:
		user, err = s.r.GetIdPasswordHashByEmail(ctx, u.Unq)
	case kindPhone:
		user, err = s.r.GetIdPasswordHashByPhone(ctx, u.Unq)
	}

	if err != nil {
		return TokenResponse{}, err
	}

	ok, err := CompareHashAndPassword(user.PasswordHash, u.Password)
	if err != nil {
		return TokenResponse{}, err
	}

	if !ok {
		return TokenResponse{}, ErrInvalidCredentials
	}

	accessToken, err := GenerateToken(user.Id, time.Minute*15, s.accessSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	refreshToken, err := RandomToken(20)
	if err != nil {
		return TokenResponse{}, err
	}

	refHash, err := RefreshTokenHash(refreshToken, s.refreshSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	err = s.r.CreateSession(
		ctx,
		user.Id,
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
	refreshToken, err := RandomToken(20)
	if err != nil {
		return TokenResponse{}, err
	}

	refHash, err := RefreshTokenHash(refreshToken, s.refreshSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	ph, err := GenerateHash(u.Password, &params)
	if err != nil {
		return TokenResponse{}, err
	}

	uc := domain.UserCreate{
		Email:        u.Email,
		Phone:        u.Phone,
		PasswordHash: unsafe.String(unsafe.SliceData(ph), len(ph)),
		Role:         domain.UserRole,
		Name:         u.Name,
	}

	userId, err := s.r.CreateUserWithSession(ctx, uc, refHash)
	if err != nil {
		return TokenResponse{}, err
	}

	accessToken, err := GenerateToken(userId, time.Minute*15, s.accessSecret)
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
	oldRefHash, err := RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	newToken, err := RandomToken(20)
	if err != nil {
		return TokenResponse{}, err
	}

	newRefHash, err := RefreshTokenHash(newToken, s.refreshSecret)
	if err != nil {
		return TokenResponse{}, err
	}

	userId, err := s.r.RefreshSession(ctx, oldRefHash, newRefHash)
	if err != nil {
		return TokenResponse{}, err
	}

	accessToken, err := GenerateToken(userId, time.Minute*15, s.accessSecret)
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
	sessId, userId uuid.UUID,
) error {
	return s.r.RevokeSession(ctx, sessId, userId)
}
