package repository

import (
	"context"
	"net/netip"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

const userColumns = "id, email, phone_number, first_name, created_at, updated_at, purge_at"

type UserRepository struct {
	p   *pgxpool.Pool
	ttl time.Duration
}

func NewUserRepository(p *pgxpool.Pool, ttl time.Duration) UserRepository {
	return UserRepository{p, ttl}
}

// CreateUserWithSession inserts the user, its account and the session that
// logged it in as one unit, so a failed account or session insert cannot leave
// a user that can never sign in.
func (r *UserRepository) CreateUserWithSession(
	ctx context.Context,
	u domain.UserCreateDB,
	tokenHash string,
	ip netip.Addr,
) (uuid.UUID, error) {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	defer tx.Rollback(ctx)

	const insertUser = `INSERT INTO users (first_name, email, phone_number, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING id`

	var id uuid.UUID
	if err := tx.QueryRow(
		ctx, insertUser, u.Name, u.Email, u.Phone, u.PasswordHash,
	).Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	// No RowsAffected check: an INSERT either succeeds or returns an error, so
	// a zero count is not a case that can occur here.
	const insertAccount = "INSERT INTO accounts (user_id) VALUES ($1)"

	if _, err := tx.Exec(ctx, insertAccount, id); err != nil {
		return uuid.Nil(), err
	}

	// The user id doubles as the principal id — that is how principals mirrors
	// owners — so the same value feeds both rows and the sync trigger creates the
	// principals row in between.
	const insertSession = `INSERT INTO sessions (principal_id, token_hash, ip, expires_at)
		VALUES ($1, $2, $3, now() + make_interval(secs => $4))`

	if _, err := tx.Exec(
		ctx,
		insertSession,
		id,
		tokenHash,
		ip,
		r.ttl.Seconds(),
	); err != nil {
		return uuid.Nil(), err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *UserRepository) GetUserByIDPurge(
	ctx context.Context,
	id uuid.UUID,
) (domain.UserSafe, error) {
	query := "SELECT " + userColumns + " FROM users WHERE id = $1 AND purge_at IS NULL"

	var user domain.UserSafe

	err := r.p.QueryRow(ctx, query, id).Scan(
		&user.ID,
		&user.Email,
		&user.Phone,
		&user.Name,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.PurgeAt,
	)
	if err != nil {
		return domain.UserSafe{}, mapErr(err, ErrUserNotFound)
	}

	return user, nil
}

func (r *UserRepository) UpdateUserPurge(
	ctx context.Context,
	id uuid.UUID,
	u domain.UserUpdate,
) error {
	// COALESCE keeps a column untouched when its pointer is nil. A unique
	// violation on email or phone is returned as the driver error on purpose:
	// the handler maps SQLSTATE 23505 onto a per-field answer, and translating
	// it here would hide which constraint fired.
	const query = `UPDATE users SET
		first_name = COALESCE($2, first_name),
		phone_number = COALESCE($3, phone_number),
		email = COALESCE($4, email)
		WHERE id = $1 AND purge_at IS NULL`

	ct, err := r.p.Exec(ctx, query, id, u.Name, u.Phone, u.Email)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

// UpdatePasswordAndRevokeSessions rotates the password hash and expires every
// live session of that user in one transaction. Doing the revocation separately
// would leave a window where the old password is already gone but the sessions
// it created are still alive — exactly what a password change is meant to close.
//
// The caller's own access token keeps working until it expires, because it is a
// stateless JWT with no session reference; only the refresh tokens die.
func (r *UserRepository) UpdatePasswordAndRevokeSessions(
	ctx context.Context,
	id uuid.UUID,
	passwordHash string,
) error {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	const updatePassword = "UPDATE users SET password_hash = $1 WHERE id = $2 AND purge_at IS NULL"

	ct, err := tx.Exec(ctx, updatePassword, passwordHash, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	// No RowsAffected check: a user with no live session is not a failure.
	revoke := "UPDATE sessions SET expires_at = " + revokedExpiry +
		" WHERE principal_id = $1 AND expires_at > now()"

	if _, err := tx.Exec(ctx, revoke, id); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// DeleteUserPurge marks the account for erasure after purgeDelay.
func (r *UserRepository) DeleteUserPurge(
	ctx context.Context,
	id uuid.UUID,
) error {
	// IS NULL, not "<> NULL": comparing to NULL yields NULL, which never passes
	// a WHERE clause, so the old form matched no row and made DELETE /me
	// unreachable for every user.
	const query = "UPDATE users SET purge_at = $2 WHERE id = $1 AND purge_at IS NULL"

	ct, err := r.p.Exec(ctx, query, id, time.Now().Add(purgeDelay))
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

func (r *UserRepository) GetUsers(
	ctx context.Context,
	offset, limit uint64,
) ([]domain.UserSafe, error) {
	const query = "SELECT " + userColumns + `
		FROM users
		WHERE purge_at IS NULL
		ORDER BY created_at DESC
		OFFSET $1 LIMIT $2`

	if limit > maxPageCap {
		limit = maxPageCap
	}

	if offset > maxPageOffset {
		offset = maxPageOffset
	}

	users := make([]domain.UserSafe, 0, limit)

	rows, err := r.p.Query(ctx, query, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var u domain.UserSafe

		if err := rows.Scan(
			&u.ID,
			&u.Email,
			&u.Phone,
			&u.Name,
			&u.CreatedAt,
			&u.UpdatedAt,
			&u.PurgeAt,
		); err != nil {
			return nil, err
		}

		users = append(users, u)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}
