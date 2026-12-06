package repository

import (
	"context"
	"net/netip"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

// sessionColumns is shared by every session read so the list cannot drift from
// the Scan targets. token_hash is deliberately absent: no caller needs the hash
// back, and selecting it invites it into a response struct.
//
// principal_id names the owner, a row in either users or staff; since 00002 that
// is what a session belongs to.
const sessionColumns = "id, principal_id, ip, created_at, expires_at"

// revokedExpiry expires a session without breaking CHECK (expires_at >
// created_at). Using the application clock here is unsafe: when the API host
// trails the database clock, now() can be earlier than created_at and the
// update fails outright.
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
		// Not a missing owner: these statements are keyed on the session, so a
		// zero count means it was already gone or already expired.
		return ErrSessionNotFound
	}

	return nil
}

// RefreshSession rotates the token hash and returns the owner together with its
// role, because the caller has to mint a new access token and a staff session
// must not come back as a client token.
//
// The role is not stored on principals: it is 'user' for a row in users and
// staff.role otherwise, so there is one place to change an employee's role.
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
		FROM rotated r
		JOIN principals p ON p.id = r.principal_id
		LEFT JOIN staff s ON s.id = r.principal_id`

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

	// Both bounds reach SQL as bigint and one of them sizes a make(), so they
	// are clamped here rather than trusted from the caller. A uint64 above
	// MaxInt64 cannot even be encoded into int8, and an unclamped capacity
	// panics with "makeslice: cap out of range".
	if limit > maxPageCap {
		limit = maxPageCap
	}
	if offset > maxPageOffset {
		offset = maxPageOffset
	}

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
