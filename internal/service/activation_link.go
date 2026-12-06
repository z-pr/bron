package service

import (
	"context"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

type ActivationLinkRepository interface {
	CreateActivationLink(
		context.Context,
		uuid.UUID,
		time.Duration,
	) (uuid.UUID, error)

	ActivateLink(context.Context, string, string) error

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
	r ActivationLinkRepository

	linkTTL time.Duration
}

func NewActivationLinkService(
	r ActivationLinkRepository,
	linkTTL time.Duration,
) ActivationLinkService {
	return ActivationLinkService{r, linkTTL}
}

func (s *ActivationLinkService) CreateActivationLink(
	ctx context.Context,
	staffID uuid.UUID,
) (uuid.UUID, error) {
	return s.r.CreateActivationLink(ctx, staffID, s.linkTTL)
}

func (s *ActivationLinkService) ActivateLink(
	ctx context.Context,
	login, password string,
) error {
	passHash, err := cred.GenerateHash(password, &cred.DefaultParams)
	if err != nil {
		return err
	}

	return s.r.ActivateLink(ctx, login, string(passHash))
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
