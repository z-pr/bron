package repository

import (
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

const staffActivityColumns = "id, staff_id, action, entity_type, entity_id, details, created_at"

type StaffActivityRepository struct {
	p *pgxpool.Pool
}

func NewStaffActivityRepository(p *pgxpool.Pool) StaffActivityRepository {
	return StaffActivityRepository{p}
}

func scanStaffActivity(row pgx.Row) (domain.StaffActivity, error) {
	var (
		a   domain.StaffActivity
		raw []byte
	)

	if err := row.Scan(
		&a.ID,
		&a.StaffID,
		&a.Action,
		&a.EntityType,
		&a.EntityID,
		&raw,
		&a.CreatedAt,
	); err != nil {
		return domain.StaffActivity{}, err
	}

	a.Details = jsontext.Value(raw)

	return a, nil
}

func (r *StaffActivityRepository) CreateActivity(
	ctx context.Context,
	c domain.StaffActivityCreate,
) (uuid.UUID, error) {
	details := []byte("{}")
	if c.Details != nil {
		b, err := json.Marshal(c.Details)
		if err != nil {
			return uuid.Nil(), err
		}
		details = b
	}

	const query = `INSERT INTO staff_activities (
		staff_id, action, entity_type, entity_id, details
	) VALUES ($1, $2, $3, $4, $5)
	RETURNING id`

	var id uuid.UUID
	if err := r.p.QueryRow(
		ctx,
		query,
		c.StaffID,
		c.Action,
		c.EntityType,
		c.EntityID,
		details,
	).Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *StaffActivityRepository) GetActivityByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.StaffActivity, error) {
	a, err := scanStaffActivity(
		r.p.QueryRow(
			ctx,
			"SELECT "+staffActivityColumns+" FROM staff_activities WHERE id = $1",
			id,
		),
	)
	if err != nil {
		return domain.StaffActivity{}, mapErr(err, ErrStaffActivityNotFound)
	}

	return a, nil
}

func (r *StaffActivityRepository) GetActivities(
	ctx context.Context,
	offset, limit uint64,
	f domain.StaffActivityFilter,
) ([]domain.StaffActivity, error) {
	const query = "SELECT " + staffActivityColumns + `
		FROM staff_activities
		WHERE ($1::uuid IS NULL OR staff_id = $1)
			AND ($2::text IS NULL OR entity_type = $2)
			AND ($3::uuid IS NULL OR entity_id = $3)
			AND action = ANY($4::text[])
		ORDER BY id DESC
		OFFSET $5 LIMIT $6`

	if limit > maxPageCap {
		limit = maxPageCap
	}

	if offset > maxPageOffset {
		offset = maxPageOffset
	}

	actions := f.Actions
	if len(actions) == 0 {
		actions = domain.StaffActivityActionsAll
	}

	var entityType *string
	if f.EntityType != nil {
		s := string(*f.EntityType)
		entityType = &s
	}

	activities := make([]domain.StaffActivity, 0, limit)

	rows, err := r.p.Query(
		ctx,
		query,
		f.StaffID,
		entityType,
		f.EntityID,
		actions,
		offset,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		a, err := scanStaffActivity(rows)
		if err != nil {
			return nil, err
		}

		activities = append(activities, a)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return activities, nil
}
