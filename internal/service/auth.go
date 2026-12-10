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
	var fields []FieldError

	unq, fe := validIdentifier(u.Unq)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if fe := validPassword("password", u.Password); fe != nil {
		fields = append(fields, *fe)
	}

	if len(fields) > 0 {
		return domain.TokenResponse{}, invalidFields(fields...)
	}

	user, err := s.r.GetCredentials(ctx, unq)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return domain.TokenResponse{}, ErrInvalidCredentials
		}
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

	refreshToken, refHash, err := newRefreshTokenPair(s.refreshSecret)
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
	var fields []FieldError

	name, fe := validNameField("name", u.Name)
	if fe != nil {
		fields = append(fields, *fe)
	}

	email, fe := validEmail("email", u.Email)
	if fe != nil {
		fields = append(fields, *fe)
	}

	phone, fe := validPhone("phone_number", u.Phone)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if fe := validPassword("password", u.Password); fe != nil {
		fields = append(fields, *fe)
	}

	if len(fields) > 0 {
		return domain.TokenResponse{}, invalidFields(fields...)
	}

	passHash, err := cred.GenerateHash(u.Password, &cred.DefaultParams)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	refreshToken, refHash, err := newRefreshTokenPair(s.refreshSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	uc := domain.UserCreateDB{
		Email:        email,
		Phone:        phone,
		PasswordHash: string(passHash),
		Name:         name,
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
	return refreshSession(
		ctx,
		s.r,
		s.refreshSecret,
		s.accessSecret,
		s.accessTTL,
		token,
	)
}

func (s *AuthService) RevokeSession(
	ctx context.Context,
	userID uuid.UUID,
	token, jti string,
) error {
	return revokeSession(
		ctx,
		s.r,
		s.revoker,
		s.refreshSecret,
		s.accessTTL,
		userID,
		token,
		jti,
	)
}

func (s *AuthService) Restore(
	ctx context.Context,
	u domain.UserRestoreRequest,
) error {
	var fields []FieldError

	unq, fe := validIdentifier(u.Unq)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if fe := validPassword("password", u.Password); fe != nil {
		fields = append(fields, *fe)
	}

	if fe := validPassword("new_password", u.NewPassword); fe != nil {
		fields = append(fields, *fe)
	}

	if len(fields) > 0 {
		return invalidFields(fields...)
	}

	user, err := s.r.GetDeletedCredentials(ctx, unq)
	if err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return ErrInvalidCredentials
		}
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
