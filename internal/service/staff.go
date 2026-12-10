package service

import (
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/pkg/validate"
)

type StaffRepository interface {
	CreateStaffWithActivationLink(
		context.Context,
		domain.StaffCreate,
		string,
		time.Duration,
	) (uuid.UUID, error)

	GetStaffMe(context.Context, uuid.UUID) (domain.StaffSafe, error)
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

type StaffService struct {
	r          StaffRepository
	linkSecret string
	linkTTL    time.Duration
}

func NewStaffService(
	r StaffRepository,
	linkTTL time.Duration,
	linkSecret string,
) StaffService {
	return StaffService{
		r:          r,
		linkSecret: linkSecret,
		linkTTL:    linkTTL,
	}
}

func (s *StaffService) CreateStaff(
	ctx context.Context,
	c domain.StaffCreate,
) (domain.ActivationLinkCreated, error) {
	c.PasswordHash = ""

	secret, err := cred.RandomToken(15)
	if err != nil {
		return domain.ActivationLinkCreated{}, err
	}

	secretHash, err := cred.RefreshTokenHash(secret, s.linkSecret)
	if err != nil {
		return domain.ActivationLinkCreated{}, err
	}

	linkID, err := s.r.CreateStaffWithActivationLink(
		ctx,
		c,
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

func (s *StaffService) GetStaffMe(
	ctx context.Context,
	id uuid.UUID,
) (domain.StaffSafe, error) {
	return s.r.GetStaffMe(ctx, id)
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
	var fields []validate.FieldError

	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if len(kinds) == 0 {
		kinds = domain.StaffAll
	} else {
		normalized := make([]domain.StaffKind, 0, len(kinds))
		for _, raw := range kinds {
			k := domain.StaffKind(strings.TrimSpace(string(raw)))
			switch k {
			case domain.StaffPending, domain.StaffActivated, domain.StaffBlocked:
				normalized = append(normalized, k)
			default:
				fields = append(fields, validate.FieldError{Field: "status", Code: validate.CodeInvalidValue})
				normalized = nil
			}
			if normalized == nil {
				break
			}
		}
		kinds = normalized
	}

	if len(fields) > 0 {
		return nil, validate.Fields(fields...)
	}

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
