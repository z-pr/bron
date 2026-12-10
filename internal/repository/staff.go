package repository

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

const staffSelect = "SELECT id, login, first_name, last_name, status, created_at, updated_at FROM staff"

type StaffRepository struct {
	p *pgxpool.Pool
}

func NewStaffRepository(p *pgxpool.Pool) StaffRepository {
	return StaffRepository{p}
}

func (r *StaffRepository) Begin(ctx context.Context) (pgx.Tx, error) {
	return r.p.Begin(ctx)
}

func scanStaffSafe(row pgx.Row) (domain.StaffSafe, error) {
	var staff domain.StaffSafe

	err := row.Scan(
		&staff.ID,
		&staff.Login,
		&staff.FirstName,
		&staff.LastName,
		&staff.Status,
		&staff.CreatedAt,
		&staff.UpdatedAt,
	)
	if err != nil {
		return domain.StaffSafe{}, mapErr(err, ErrStaffNotFound)
	}

	return staff, nil
}

func (r *StaffRepository) GetStaffMe(
	ctx context.Context,
	id uuid.UUID,
) (domain.StaffSafe, error) {
	return scanStaffSafe(r.p.QueryRow(ctx, staffSelect+" WHERE id = $1", id))
}

func (r *StaffRepository) GetStaffByLogin(
	ctx context.Context,
	login string,
) (domain.StaffSafe, error) {
	return scanStaffSafe(
		r.p.QueryRow(
			ctx,
			staffSelect+" WHERE login = $1 AND role <> 'admin'",
			login,
		),
	)
}

func (r *StaffRepository) GetStaffByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.StaffSafe, error) {
	return scanStaffSafe(
		r.p.QueryRow(ctx, staffSelect+" WHERE id = $1 AND role <> 'admin'", id),
	)
}

func (r *StaffRepository) CreateStaff(
	ctx context.Context,
	tx pgx.Tx,
	c domain.StaffCreate,
) (uuid.UUID, error) {
	const query = `INSERT INTO staff (first_name, last_name)
		VALUES ($1, $2)
		RETURNING id`

	return r.create(tx.QueryRow(ctx, query, c.FirstName, c.LastName))
}

func (r *StaffRepository) CreateStaffWithActivationLink(
	ctx context.Context,
	c domain.StaffCreate,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	defer tx.Rollback(ctx)

	staffID, err := r.CreateStaff(ctx, tx, c)
	if err != nil {
		return uuid.Nil(), err
	}

	const insertLink = `INSERT INTO activation_links (staff_id, secret_hash, expires_at)
		VALUES ($1, $2, now() + make_interval(secs => $3))
		RETURNING id`

	var linkID uuid.UUID
	if err := tx.QueryRow(ctx, insertLink, staffID, secretHash, ttl.Seconds()).
		Scan(&linkID); err != nil {
		return uuid.Nil(), err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), err
	}

	return linkID, nil
}

func (r *StaffRepository) CreateAdmin(
	ctx context.Context,
	c domain.StaffCreate,
) (uuid.UUID, error) {
	const query = `INSERT INTO staff (login, first_name, password_hash, role, status)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`

	return r.create(r.p.QueryRow(
		ctx,
		query,
		c.Login,
		c.FirstName,
		c.PasswordHash,
		domain.RoleAdmin,
		domain.StaffActivated,
	))
}

func (r *StaffRepository) create(
	row pgx.Row,
) (uuid.UUID, error) {
	var id uuid.UUID

	if err := row.Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *StaffRepository) UpdateStaffPassword(
	ctx context.Context,
	id uuid.UUID,
	passwordHash string,
) error {
	const query = "UPDATE staff SET password_hash = $2 WHERE id = $1 AND status = 'activated'"

	ct, err := r.p.Exec(ctx, query, id, passwordHash)
	if err != nil {
		return err
	}

	if ct.RowsAffected() > 0 {
		return nil
	}

	return ErrStaffNotActivatedOrNotFound
}

func (r *StaffRepository) GetStaff(
	ctx context.Context,
	offset, limit uint64,
	kinds []domain.StaffKind,
) ([]domain.StaffSafe, error) {
	const query = staffSelect + `
		WHERE role <> 'admin' AND status = ANY($1::text[])
		ORDER BY (status = 'activated') DESC, created_at DESC
		OFFSET $2 LIMIT $3`

	staff := make([]domain.StaffSafe, 0, limit)

	rows, err := r.p.Query(ctx, query, kinds, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var s domain.StaffSafe

		if err := rows.Scan(
			&s.ID,
			&s.Login,
			&s.FirstName,
			&s.LastName,
			&s.Status,
			&s.CreatedAt,
			&s.UpdatedAt,
		); err != nil {
			return nil, err
		}

		staff = append(staff, s)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return staff, nil
}

func (r *StaffRepository) BlockStaff(
	ctx context.Context,
	staffID uuid.UUID,
) error {
	const query = "UPDATE staff SET status = 'blocked' WHERE id = $1 AND status = 'activated' AND role <> 'admin'"

	ct, err := r.p.Exec(ctx, query, staffID)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrStaffNotActivatedOrNotFound
	}

	return nil
}

func (r *StaffRepository) UnblockStaff(
	ctx context.Context,
	staffID uuid.UUID,
) error {
	const query = "UPDATE staff SET status = 'activated' WHERE id = $1 AND status = 'blocked' AND role <> 'admin'"

	ct, err := r.p.Exec(ctx, query, staffID)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrStaffNotBlockedOrNotFound
	}

	return nil
}

func (r *StaffRepository) GetStaffCredentials(
	ctx context.Context,
	login string,
) (domain.StaffCredentials, error) {
	const query = `SELECT id, password_hash, role FROM staff
		WHERE login = $1 AND status = 'activated' AND password_hash IS NOT NULL AND password_hash <> ''`

	var c domain.StaffCredentials

	err := r.p.QueryRow(ctx, query, login).Scan(&c.ID, &c.PasswordHash, &c.Role)
	if err != nil {
		return domain.StaffCredentials{}, mapErr(err, ErrStaffNotFound)
	}

	return c, nil
}
