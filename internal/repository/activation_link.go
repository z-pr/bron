package repository

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

const activationLinkColumns = "id, staff_id, status, created_at, expires_at, activated_at"

type ActivationLinkRepository struct {
	p *pgxpool.Pool
}

func NewActivationLinkRepository(p *pgxpool.Pool) ActivationLinkRepository {
	return ActivationLinkRepository{p}
}

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *ActivationLinkRepository) createActivationLink(
	ctx context.Context,
	q rowQuerier,
	staffID uuid.UUID,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	const query = `INSERT INTO activation_links (staff_id, secret_hash, expires_at)
		SELECT $1, $2, now() + make_interval(secs => $3)
		WHERE NOT EXISTS (
			SELECT 1 FROM activation_links
			WHERE staff_id = $1
				AND status <> 'revoked'
				AND expires_at > now()
		)
		RETURNING id`

	var id uuid.UUID

	err := q.QueryRow(ctx, query, staffID, secretHash, ttl.Seconds()).Scan(&id)
	if err != nil {
		return uuid.Nil(), mapErr(err, ErrActivationLinkAlreadyExists)
	}

	return id, nil
}

func (r *ActivationLinkRepository) CreateActivationLink(
	ctx context.Context,
	staffID uuid.UUID,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	return r.createActivationLink(ctx, r.p, staffID, secretHash, ttl)
}

func (r *ActivationLinkRepository) CreateActivationLinkTx(
	ctx context.Context,
	tx pgx.Tx,
	staffID uuid.UUID,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	return r.createActivationLink(ctx, tx, staffID, secretHash, ttl)
}

func (r *ActivationLinkRepository) ActivateLink(
	ctx context.Context,
	id uuid.UUID,
	secretHash, login, passwordHash string,
) (uuid.UUID, domain.Role, error) {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return uuid.Nil(), "", err
	}
	defer tx.Rollback(ctx)

	const selectStaff = `SELECT id, role FROM staff
		WHERE login = $1 AND status = 'pending'
		FOR UPDATE`

	var (
		staffID uuid.UUID
		role    string
	)
	if err := tx.QueryRow(ctx, selectStaff, login).Scan(&staffID, &role); err != nil {
		return uuid.Nil(), "", mapErr(err, ErrStaffNotPendingOrNotFound)
	}

	const activateLink = `UPDATE activation_links
		SET status = 'activated', activated_at = now()
		WHERE id = $1
			AND staff_id = $2
			AND secret_hash = $3
			AND status = 'pending'
			AND expires_at > now()`

	ct, err := tx.Exec(ctx, activateLink, id, staffID, secretHash)
	if err != nil {
		return uuid.Nil(), "", err
	}

	if ct.RowsAffected() == 0 {
		return uuid.Nil(), "", ErrActivationLinkExpiredOrActivated
	}

	const activateStaff = `UPDATE staff
		SET password_hash = $2, status = 'activated'
		WHERE id = $1 AND status = 'pending'`

	ct, err = tx.Exec(ctx, activateStaff, staffID, passwordHash)
	if err != nil {
		return uuid.Nil(), "", err
	}

	if ct.RowsAffected() == 0 {
		return uuid.Nil(), "", ErrStaffNotPendingOrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), "", err
	}

	return staffID, domain.Role(role), nil
}

func (r *ActivationLinkRepository) GetStaffActivationLinks(
	ctx context.Context,
	staffID uuid.UUID,
	offset, limit uint64,
	kinds []domain.ActivationLinkStatus,
) ([]domain.ActivationLink, error) {
	const query = "SELECT " + activationLinkColumns + `
		FROM activation_links
		WHERE staff_id = $1 AND status = ANY($2::text[])
		ORDER BY created_at DESC
		OFFSET $3 LIMIT $4`

	if limit > maxPageCap {
		limit = maxPageCap
	}

	if offset > maxPageOffset {
		offset = maxPageOffset
	}

	links := make([]domain.ActivationLink, 0, limit)

	rows, err := r.p.Query(ctx, query, staffID, kinds, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var link domain.ActivationLink

		if err := rows.Scan(
			&link.ID,
			&link.StaffID,
			&link.Status,
			&link.CreatedAt,
			&link.ExpiresAt,
			&link.ActivatedAt,
		); err != nil {
			return nil, err
		}

		links = append(links, link)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return links, nil
}

func (r *ActivationLinkRepository) GetStaffActivationLink(
	ctx context.Context,
	id, staffID uuid.UUID,
) (domain.ActivationLink, error) {
	const query = "SELECT " + activationLinkColumns +
		" FROM activation_links WHERE id = $1 AND staff_id = $2"

	var link domain.ActivationLink

	if err := r.p.QueryRow(ctx, query, id, staffID).Scan(
		&link.ID,
		&link.StaffID,
		&link.Status,
		&link.CreatedAt,
		&link.ExpiresAt,
		&link.ActivatedAt,
	); err != nil {
		return domain.ActivationLink{}, mapErr(err, ErrActivationLinkNotFound)
	}

	return link, nil
}

func (r *ActivationLinkRepository) RevokeActivationLink(
	ctx context.Context,
	id, staffID uuid.UUID,
) error {
	query := "UPDATE activation_links SET status = 'revoked', expires_at = " + revokedExpiry + `
		WHERE id = $1 AND staff_id = $2 AND status = 'pending' AND expires_at > now()`

	ct, err := r.p.Exec(ctx, query, id, staffID)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrActivationLinkNotFound
	}

	return nil
}

func (r *ActivationLinkRepository) RevokeActivationLinks(
	ctx context.Context,
	staffID uuid.UUID,
) error {
	query := "UPDATE activation_links SET status = 'revoked', expires_at = " + revokedExpiry + `
		WHERE staff_id = $1 AND status = 'pending' AND expires_at > now()`

	_, err := r.p.Exec(ctx, query, staffID)
	return err
}
