package service

import (
	"context"
	"strings"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/cred"
	"github.com/z-pr/bron/internal/domain"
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
	var fields []FieldError

	firstName, fe := validNameField("first_name", c.FirstName)
	if fe != nil {
		fields = append(fields, *fe)
	}

	var lastName domain.Null[string]
	if c.LastName.Valid {
		ln, fe := validNameField("last_name", c.LastName.Val)
		if fe != nil {
			fields = append(fields, *fe)
		} else {
			lastName = domain.Some(ln)
		}
	}

	if len(fields) > 0 {
		return domain.ActivationLinkCreated{}, invalidFields(fields...)
	}

	c.FirstName = firstName
	c.LastName = lastName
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
	norm, fe := validLogin(login)
	if fe != nil {
		return domain.StaffSafe{}, invalidFields(*fe)
	}

	return s.r.GetStaffByLogin(ctx, norm)
}

func (s *StaffService) GetStaff(
	ctx context.Context,
	offset, limit uint64,
	kinds []domain.StaffKind,
) ([]domain.StaffSafe, error) {
	var fields []FieldError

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
				fields = append(fields, FieldError{Field: "status", Code: CodeInvalidValue})
				normalized = nil
			}
			if normalized == nil {
				break
			}
		}
		kinds = normalized
	}

	if len(fields) > 0 {
		return nil, invalidFields(fields...)
	}

	return s.r.GetStaff(ctx, offset, limit, kinds)
}

func (s *StaffService) UpdatePassword(
	ctx context.Context,
	id uuid.UUID,
	pass string,
) error {
	if fe := validPassword("new_password", pass); fe != nil {
		return invalidFields(*fe)
	}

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
