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
	r AuthRepository

	accessSecret  string
	refreshSecret string

	accessTTL time.Duration
}

func NewAuthService(
	r AuthRepository,
	accessSecret string,
	refreshSecret string,
	accessTTL time.Duration,
) AuthService {
	return AuthService{r, accessSecret, refreshSecret, accessTTL}
}

// Login stores ip as the origin address of the session it creates.
//
// The identifier arrives already canonicalised: the caller is responsible for
// the shape of the input, this layer only for what storage and crypto need.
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

	// A client token always carries the client role; the staff roles come from
	// staff.role and are resolved when an employee signs in.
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

// Register stores ip as the origin address of the session created with the user.
// The field values are taken as given — shaping and bounds are enforced at the
// edge — so the only expensive step left here is the password hash.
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

// Refresh rotates the refresh token and issues a matching access token. The
// old token stops working in the same statement, so a replayed one is rejected.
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

	// Every owner resolves to a role. An empty one means a principal with no row
	// in either table — the mirror trigger makes that impossible while it holds,
	// and minting a role-less token is how the corruption would go unnoticed.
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
	token string,
) error {
	tokenHash, err := cred.RefreshTokenHash(token, s.refreshSecret)
	if err != nil {
		return err
	}

	return s.r.RevokeSessionByTokenHash(ctx, userID, tokenHash)
}

// newRefreshToken returns the plaintext token for the client and its HMAC for
// storage. The plaintext is never persisted.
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
