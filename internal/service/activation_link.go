package service

import (
	"context"
	"net/netip"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

type SessionCreator interface {
	CreateSession(context.Context, uuid.UUID, string, netip.Addr) error
}

type ActivationLinkRepository interface {
	CreateActivationLink(
		context.Context,
		uuid.UUID,
		string,
		time.Duration,
	) (uuid.UUID, error)

	ActivateLink(
		context.Context,
		uuid.UUID,
		string,
		string,
		string,
	) (uuid.UUID, domain.Role, error)

	GetStaffActivationLinks(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
		[]domain.ActivationLinkStatus,
	) ([]domain.ActivationLink, error)

	GetStaffActivationLink(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (domain.ActivationLink, error)

	RevokeActivationLink(context.Context, uuid.UUID, uuid.UUID) error
	RevokeActivationLinks(context.Context, uuid.UUID) error
}

type ActivationLinkService struct {
	r        ActivationLinkRepository
	sessions SessionCreator

	linkTTL       time.Duration
	linkSecret    string
	accessSecret  string
	refreshSecret string
	accessTTL     time.Duration
}

func NewActivationLinkService(
	r ActivationLinkRepository,
	sessions SessionCreator,
	linkTTL time.Duration,
	linkSecret string,
	accessSecret string,
	refreshSecret string,
	accessTTL time.Duration,
) ActivationLinkService {
	return ActivationLinkService{
		r:             r,
		sessions:      sessions,
		linkTTL:       linkTTL,
		linkSecret:    linkSecret,
		accessSecret:  accessSecret,
		refreshSecret: refreshSecret,
		accessTTL:     accessTTL,
	}
}

func (s *ActivationLinkService) CreateActivationLink(
	ctx context.Context,
	staffID uuid.UUID,
) (domain.ActivationLinkCreated, error) {
	secret, err := cred.RandomToken(15)
	if err != nil {
		return domain.ActivationLinkCreated{}, err
	}

	secretHash, err := cred.RefreshTokenHash(secret, s.linkSecret)
	if err != nil {
		return domain.ActivationLinkCreated{}, err
	}

	linkID, err := s.r.CreateActivationLink(
		ctx,
		staffID,
		secretHash,
		s.linkTTL,
	)
	if err != nil {
		return domain.ActivationLinkCreated{}, err
	}

	return domain.ActivationLinkCreated{
		LinkID: linkID,
		Secret: secret,
	}, nil
}

func (s *ActivationLinkService) ActivateLink(
	ctx context.Context,
	ip netip.Addr,
	id uuid.UUID,
	secret, login, password string,
) (domain.TokenResponse, error) {
	secretHash, err := cred.RefreshTokenHash(secret, s.linkSecret)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	passHash, err := cred.GenerateHash(password, &cred.DefaultParams)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	staffID, role, err := s.r.ActivateLink(
		ctx,
		id,
		secretHash,
		login,
		string(passHash),
	)
	if err != nil {
		return domain.TokenResponse{}, err
	}

	if role == "" {
		return domain.TokenResponse{}, ErrPrincipalWithoutRole
	}

	accessToken, err := cred.GenerateToken(
		staffID,
		role,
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

	if err := s.sessions.CreateSession(ctx, staffID, refHash, ip); err != nil {
		return domain.TokenResponse{}, err
	}

	return domain.TokenResponse{
		Access:  accessToken,
		Refresh: refreshToken,
	}, nil
}

func (s *ActivationLinkService) GetStaffActivationLinks(
	ctx context.Context,
	staffID uuid.UUID,
	offset, limit uint64,
	kinds []domain.ActivationLinkStatus,
) ([]domain.ActivationLink, error) {
	return s.r.GetStaffActivationLinks(ctx, staffID, offset, limit, kinds)
}

func (s *ActivationLinkService) GetStaffActivationLink(
	ctx context.Context,
	id, staffID uuid.UUID,
) (domain.ActivationLink, error) {
	return s.r.GetStaffActivationLink(ctx, id, staffID)
}

func (s *ActivationLinkService) RevokeActivationLink(
	ctx context.Context,
	id, staffID uuid.UUID,
) error {
	return s.r.RevokeActivationLink(ctx, id, staffID)
}

func (s *ActivationLinkService) RevokeActivationLinks(
	ctx context.Context,
	staffID uuid.UUID,
) error {
	return s.r.RevokeActivationLinks(ctx, staffID)
}
