package repository

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/z-pr/bron/internal/domain"
)

func (r *UserRepository) CreateSession(
	ctx context.Context,
	userID uuid.UUID,
	tokenHash string,
) error {
	const query = "INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3)"

	ct, err := r.p.Exec(ctx, query, userID, tokenHash, time.Now().Add(r.ttl))
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

func (r *UserRepository) GetSessionByTokenHash(
	ctx context.Context,
	tokenHash string,
) (domain.Session, error) {
	const query = "SELECT * FROM sessions WHERE token_hash = $1"

	var session domain.Session
	if err := r.p.QueryRow(ctx, query, tokenHash).Scan(
		&session.ID, &session.UserID, &session.TokenHash, &session.CreatedAt, &session.ExpiresAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.Session{}, fmt.Errorf("%w: %v", ErrUserNotFound, err)
		}
		return domain.Session{}, err
	}

	return session, nil
}

func (r *UserRepository) RevokeSessionByTokenHash(
	ctx context.Context,
	userID uuid.UUID,
	tokenHash string,
) error {
	const query = "UPDATE sessions SET expires_at = NULL WHERE user_id = $1 AND token_hash = $2"

	ct, err := r.p.Exec(ctx, query, userID, tokenHash)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

func (r *UserRepository) RevokeSession(
	ctx context.Context,
	sessID, userID uuid.UUID,
) error {
	const query = "UPDATE sessions SET expires_at = NULL WHERE id = $1 AND user_id = $2"

	ct, err := r.p.Exec(ctx, query, sessID, userID)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

func (r *UserRepository) RefreshSession(
	ctx context.Context,
	oldTokenHash, newTokenHash string,
) (uuid.UUID, error) {
	const query = `UPDATE sessions SET token_hash = $1, expires_at = $2
		WHERE token_hash = $3 AND expires_at > now() AND expires_at <> NULL
		RETURNING user_id`

	var id uuid.UUID
	if err := r.p.QueryRow(ctx, query, newTokenHash, time.Now().Add(r.ttl), oldTokenHash).
		Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil(), fmt.Errorf(
				"%w: %v",
				ErrSessionNotFound,
				err,
			)
		}
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *UserRepository) GetSession(
	ctx context.Context,
	id uuid.UUID,
) (domain.Session, error) {
	const query = "SELECT * FROM sessions WHERE id = $1"

	var session domain.Session
	if err := r.p.QueryRow(ctx, query, id).
		Scan(&session.ID, &session.UserID, &session.TokenHash, &session.CreatedAt, &session.ExpiresAt); err != nil {
		return domain.Session{}, err
	}

	return session, nil
}

func (r *UserRepository) GetSessionSafe(
	ctx context.Context,
	id uuid.UUID,
) (domain.SessionSafe, error) {
	const query = "SELECT id, user_id, created_at, expires_at FROM sessions WHERE id = $1"

	var session domain.SessionSafe
	if err := r.p.QueryRow(ctx, query, id).
		Scan(&session.ID, &session.UserID, &session.CreatedAt, &session.ExpiresAt); err != nil {
		return domain.SessionSafe{}, err
	}

	return session, nil
}

func (r *UserRepository) GetUserSessions(
	ctx context.Context,
	userID uuid.UUID,
	offset, limit uint,
) ([]domain.SessionList, error) {
	sess := make([]domain.SessionList, 0, limit)

	const query = "SELECT id, user_id, created_at, expires_at FROM sessions WHERE user_id = $1 OFFSET $2 LIMIT $3"

	rows, err := r.p.Query(ctx, query, userID, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var session domain.SessionList

		if err := rows.Scan(
			&session.ID,
			&session.CreatedAt,
			&session.ExpiresAt,
		); err != nil {
			return nil, err
		}

		sess = append(sess, session)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return sess, nil
}
