package repository

import (
	"context"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

const activationLinkColumns = "id, staff_id, status, created_at, expires_at, activated_at, revoked_at"

type ActivationLinkRepository struct {
	p *pgxpool.Pool
}

func NewActivationLinkRepository(p *pgxpool.Pool) ActivationLinkRepository {
	return ActivationLinkRepository{p}
}

func (r *ActivationLinkRepository) CreateActivationLink(
	ctx context.Context,
	staffID uuid.UUID,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	defer tx.Rollback(ctx)

	id, err := r.createActivationLink(ctx, tx, staffID, secretHash, ttl)
	if err != nil {
		return uuid.Nil(), err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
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

func (r *ActivationLinkRepository) createActivationLink(
	ctx context.Context,
	tx pgx.Tx,
	staffID uuid.UUID,
	secretHash string,
	ttl time.Duration,
) (uuid.UUID, error) {
	var status string
	if err := tx.QueryRow(
		ctx,
		"SELECT status FROM staff WHERE id = $1 FOR UPDATE",
		staffID,
	).Scan(&status); err != nil {
		return uuid.Nil(), mapErr(err, ErrStaffNotPendingOrNotFound)
	}

	if status != string(domain.StaffPending) {
		return uuid.Nil(), ErrStaffNotPendingOrNotFound
	}

	const query = `INSERT INTO activation_links (staff_id, secret_hash, expires_at)
		SELECT $1, $2, now() + make_interval(secs => $3)
		WHERE NOT EXISTS (
			SELECT 1 FROM activation_links
			WHERE staff_id = $1
				AND status = 'pending'
				AND expires_at > now()
		)
		RETURNING id`

	var id uuid.UUID
	if err := tx.QueryRow(ctx, query, staffID, secretHash, ttl.Seconds()).
		Scan(&id); err != nil {
		return uuid.Nil(), mapErr(err, ErrActivationLinkAlreadyExists)
	}

	return id, nil
}

func (r *ActivationLinkRepository) ActivateLink(
	ctx context.Context,
	id uuid.UUID,
	secretHash, login, passwordHash string,
) (uuid.UUID, error) {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	defer tx.Rollback(ctx)

	const activateLink = `UPDATE activation_links
		SET status = 'activated', activated_at = now()
		WHERE id = $1
			AND secret_hash = $2
			AND status = 'pending'
			AND expires_at > now()
		RETURNING staff_id`

	var staffID uuid.UUID
	if err := tx.QueryRow(ctx, activateLink, id, secretHash).
		Scan(&staffID); err != nil {
		return uuid.Nil(), mapErr(err, ErrActivationLinkExpiredOrActivated)
	}

	const activateStaff = `UPDATE staff
		SET login = $2, password_hash = $3, status = 'activated'
		WHERE id = $1 AND status = 'pending'`

	ct, err := tx.Exec(ctx, activateStaff, staffID, login, passwordHash)
	if err != nil {
		return uuid.Nil(), err
	}

	if ct.RowsAffected() == 0 {
		return uuid.Nil(), ErrStaffNotPendingOrNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), err
	}

	return staffID, nil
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
		ORDER BY created_at DESC, id DESC
		OFFSET $3 LIMIT $4`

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
			&link.RevokedAt,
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
		&link.RevokedAt,
	); err != nil {
		return domain.ActivationLink{}, mapErr(err, ErrActivationLinkNotFound)
	}

	return link, nil
}

func (r *ActivationLinkRepository) RevokeActivationLink(
	ctx context.Context,
	id, staffID uuid.UUID,
) error {
	const query = `UPDATE activation_links
		SET status = 'revoked', revoked_at = now()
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

func (r *ActivationLinkRepository) RevokeExpiredActivationLinks(
	ctx context.Context,
) (int64, error) {
	const query = `UPDATE activation_links
		SET status = 'revoked', revoked_at = now()
		WHERE status = 'pending' AND expires_at <= now()`

	ct, err := r.p.Exec(ctx, query)
	if err != nil {
		return 0, err
	}

	return ct.RowsAffected(), nil
}

func (r *ActivationLinkRepository) DeleteRevokedActivationLinks(
	ctx context.Context,
	retention time.Duration,
) (int64, error) {
	const query = `DELETE FROM activation_links
		WHERE status = 'revoked' AND revoked_at + make_interval(secs => $1) > now()`

	ct, err := r.p.Exec(ctx, query, retention.Seconds())
	if err != nil {
		return 0, err
	}

	return ct.RowsAffected(), nil
}
