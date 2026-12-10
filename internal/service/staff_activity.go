package service

import (
	"context"
	"log/slog"
	"strings"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/pkg/validate"
)

type StaffActivityRepository interface {
	CreateActivity(
		context.Context,
		domain.StaffActivityCreate,
	) (uuid.UUID, error)

	GetActivityByID(context.Context, uuid.UUID) (domain.StaffActivity, error)

	GetActivities(
		context.Context,
		uint64,
		uint64,
		domain.StaffActivityFilter,
	) ([]domain.StaffActivity, error)
}

type ActivityRecorder interface {
	Record(context.Context, domain.StaffActivityCreate)
}

type StaffActivityService struct {
	r StaffActivityRepository
}

func NewStaffActivityService(r StaffActivityRepository) StaffActivityService {
	return StaffActivityService{r}
}

func (s *StaffActivityService) Record(
	ctx context.Context,
	c domain.StaffActivityCreate,
) {
	if _, err := s.r.CreateActivity(ctx, c); err != nil {
		slog.Error("record staff activity failed",
			"staff_id", c.StaffID,
			"action", c.Action,
			"entity_type", c.EntityType,
			"entity_id", c.EntityID,
			"err", err,
		)
	}
}

func (s *StaffActivityService) GetActivityByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.StaffActivity, error) {
	return s.r.GetActivityByID(ctx, id)
}

func (s *StaffActivityService) GetActivities(
	ctx context.Context,
	offset, limit uint64,
	f domain.StaffActivityFilter,
) ([]domain.StaffActivity, error) {
	var fields []validate.FieldError

	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if f.EntityType.Valid {
		et := domain.StaffActivityEntityType(strings.TrimSpace(string(f.EntityType.Val)))
		switch et {
		case domain.EntityHotel,
			domain.EntityHotelContact,
			domain.EntityHotelRoomClass,
			domain.EntityHotelRoom:
			f.EntityType = domain.Some(et)
		default:
			fields = append(fields, validate.FieldError{Field: "entity_type", Code: validate.CodeInvalidValue})
		}
	}

	if len(f.Actions) > 0 {
		normalized := make([]domain.StaffActivityAction, 0, len(f.Actions))
		for _, raw := range f.Actions {
			a := domain.StaffActivityAction(strings.TrimSpace(string(raw)))
			switch a {
			case domain.ActivityCreate,
				domain.ActivityUpdate,
				domain.ActivityDelete,
				domain.ActivityStatusChange:
				normalized = append(normalized, a)
			default:
				fields = append(fields, validate.FieldError{Field: "action", Code: validate.CodeInvalidValue})
				normalized = nil
			}
			if normalized == nil {
				break
			}
		}
		f.Actions = normalized
	}

	if len(fields) > 0 {
		return nil, validate.Fields(fields...)
	}

	return s.r.GetActivities(ctx, offset, limit, f)
}
