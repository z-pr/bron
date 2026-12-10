package repository

import (
	"context"
	"net/netip"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

const sessionColumns = "id, principal_id, ip, created_at, expires_at"

const revokedExpiry = "created_at + interval '1 microsecond'"

func (r *UserRepository) CreateSession(
	ctx context.Context,
	principalID uuid.UUID,
	tokenHash string,
	ip netip.Addr,
) error {
	const query = `INSERT INTO sessions (principal_id, token_hash, ip, expires_at)
		VALUES ($1, $2, $3, now() + make_interval(secs => $4))`

	if _, err := r.p.Exec(
		ctx,
		query,
		principalID,
		tokenHash,
		ip,
		r.ttl.Seconds(),
	); err != nil {
		return err
	}

	return nil
}

func (r *UserRepository) RevokeSessionByTokenHash(
	ctx context.Context,
	principalID uuid.UUID,
	tokenHash string,
) error {
	query := "UPDATE sessions SET expires_at = " + revokedExpiry +
		" WHERE principal_id = $1 AND token_hash = $2 AND expires_at > now()"

	return r.revoke(ctx, query, principalID, tokenHash)
}

func (r *UserRepository) RevokeSession(
	ctx context.Context,
	sessID, principalID uuid.UUID,
) error {
	query := "UPDATE sessions SET expires_at = " + revokedExpiry +
		" WHERE id = $1 AND principal_id = $2 AND expires_at > now()"

	return r.revoke(ctx, query, sessID, principalID)
}

func (r *UserRepository) revoke(
	ctx context.Context,
	query string,
	args ...any,
) error {
	ct, err := r.p.Exec(ctx, query, args...)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrSessionNotFound
	}

	return nil
}

func (r *UserRepository) RefreshSession(
	ctx context.Context,
	oldTokenHash, newTokenHash string,
) (uuid.UUID, domain.Role, error) {
	const query = `WITH rotated AS (
			UPDATE sessions SET token_hash = $1, expires_at = $2
			WHERE token_hash = $3 AND expires_at > now()
			RETURNING principal_id
		)
		SELECT r.principal_id,
			CASE WHEN p.kind = 'user' THEN 'user' ELSE s.role END
		FROM rotated AS r
		JOIN principals AS p ON p.id = r.principal_id
		LEFT JOIN staff AS s ON s.id = r.principal_id`

	var (
		id   uuid.UUID
		role string
	)

	err := r.p.QueryRow(ctx, query, newTokenHash, time.Now().Add(r.ttl), oldTokenHash).
		Scan(&id, &role)
	if err != nil {
		return uuid.Nil(), "", mapErr(err, ErrSessionNotFound)
	}

	return id, domain.Role(role), nil
}

func (r *UserRepository) GetSessionSafe(
	ctx context.Context,
	id uuid.UUID,
	principalID uuid.UUID,
) (domain.SessionSafe, error) {
	query := "SELECT " + sessionColumns + " FROM sessions WHERE id = $1 AND principal_id = $2"

	var session domain.SessionSafe

	if err := r.p.QueryRow(ctx, query, id, principalID).Scan(
		&session.ID,
		&session.PrincipalID,
		&session.IP,
		&session.CreatedAt,
		&session.ExpiresAt,
	); err != nil {
		return domain.SessionSafe{}, mapErr(err, ErrSessionNotFound)
	}

	return session, nil
}

func (r *UserRepository) GetUserSessionsPurge(
	ctx context.Context,
	principalID uuid.UUID,
	offset, limit uint64,
) ([]domain.SessionList, error) {
	const query = `SELECT s.id, s.created_at, s.expires_at, s.ip
		FROM sessions AS s
		JOIN users AS u ON s.principal_id = u.id
		WHERE s.principal_id = $1 AND u.purge_at IS NULL
		ORDER BY s.created_at DESC
		OFFSET $2 LIMIT $3`

	sess := make([]domain.SessionList, 0, limit)

	rows, err := r.p.Query(ctx, query, principalID, offset, limit)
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
			&session.IP,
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

func (r *UserRepository) DeleteExpiredSessions(
	ctx context.Context,
	retention time.Duration,
) (int64, error) {
	const query = `DELETE FROM sessions
		WHERE expires_at < now() - make_interval(secs => $1)`

	ct, err := r.p.Exec(ctx, query, retention.Seconds())
	if err != nil {
		return 0, err
	}

	return ct.RowsAffected(), nil
}
