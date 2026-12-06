package service

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
)

type StaffRepository interface {
	Begin(context.Context) (pgx.Tx, error)

	CreateStaff(context.Context, pgx.Tx, domain.StaffCreate) (uuid.UUID, error)

	GetStaffByID(context.Context, uuid.UUID) (domain.StaffSafe, error)
	GetStaffByLogin(context.Context, string) (domain.StaffSafe, error)
	GetStaff(
		context.Context,
		uint64,
		uint64,
		[]domain.StaffKind,
	) ([]domain.StaffSafe, error)

	UpdateStaffPassword(context.Context, uuid.UUID, string) error
	BlockStaff(context.Context, uuid.UUID) error
	UnblockStaff(context.Context, uuid.UUID) error

	GetStaffCredentials(
		context.Context,
		string,
	) (domain.StaffCredentials, error)
}

type ActivationLinkCreator interface {
	CreateActivationLinkTx(
		context.Context,
		pgx.Tx,
		uuid.UUID,
		time.Duration,
	) (uuid.UUID, error)
}

type StaffService struct {
	r   StaffRepository
	alr ActivationLinkCreator

	linkTTL time.Duration
}

func NewStaffService(
	r StaffRepository,
	alr ActivationLinkCreator,
	linkTTL time.Duration,
) StaffService {
	return StaffService{r, alr, linkTTL}
}

func (s *StaffService) CreateStaff(
	ctx context.Context,
	c domain.StaffCreate,
) (uuid.UUID, error) {
	c.PasswordHash = ""

	tx, err := s.r.Begin(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	defer tx.Rollback(ctx)

	staffID, err := s.r.CreateStaff(ctx, tx, c)
	if err != nil {
		return uuid.Nil(), err
	}

	linkID, err := s.alr.CreateActivationLinkTx(ctx, tx, staffID, s.linkTTL)
	if err != nil {
		return uuid.Nil(), err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), err
	}

	return linkID, nil
}

func (s *StaffService) GetStaffByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.StaffSafe, error) {
	return s.r.GetStaffByID(ctx, id)
}

func (s *StaffService) GetStaffByLogin(
	ctx context.Context,
	login string,
) (domain.StaffSafe, error) {
	return s.r.GetStaffByLogin(ctx, login)
}

func (s *StaffService) GetStaff(
	ctx context.Context,
	offset, limit uint64,
	kinds []domain.StaffKind,
) ([]domain.StaffSafe, error) {
	return s.r.GetStaff(ctx, offset, limit, kinds)
}

func (s *StaffService) UpdatePassword(
	ctx context.Context,
	id uuid.UUID,
	pass string,
) error {
	passHash, err := cred.GenerateHash(pass, &cred.DefaultParams)
	if err != nil {
		return err
	}

	return s.r.UpdateStaffPassword(ctx, id, string(passHash))
}

func (s *StaffService) BlockStaff(
	ctx context.Context,
	staffID uuid.UUID,
) error {
	return s.r.BlockStaff(ctx, staffID)
}

func (s *StaffService) UnblockStaff(
	ctx context.Context,
	staffID uuid.UUID,
) error {
	return s.r.UnblockStaff(ctx, staffID)
}

func (s *StaffService) GetCredentials(
	ctx context.Context,
	login string,
) (domain.StaffCredentials, error) {
	return s.r.GetStaffCredentials(ctx, login)
}
