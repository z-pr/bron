package service

import (
	"context"
	"log/slog"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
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
	return s.r.GetActivities(ctx, offset, limit, f)
}
