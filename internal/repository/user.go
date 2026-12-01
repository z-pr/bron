// Package repository
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

var (
	ErrUserNotFound    = errors.New("user not found")
	ErrSessionNotFound = errors.New("session not found")
)

type UserRepository struct {
	p   *pgxpool.Pool
	ttl time.Duration
}

func NewUserRepository(p *pgxpool.Pool, ttl time.Duration) UserRepository {
	return UserRepository{p, ttl}
}

func (r *UserRepository) CreateUser(
	ctx context.Context,
	u domain.UserCreateDB,
) error {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = r.createUser(ctx, tx, u)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *UserRepository) CreateUserWithSession(
	ctx context.Context,
	u domain.UserCreateDB,
	tokenHash string,
) (uuid.UUID, error) {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	defer tx.Rollback(ctx)

	id, err := r.createUser(ctx, tx, u)
	if err != nil {
		return uuid.Nil(), err
	}

	const query = `INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)`

	expiresAt := time.Now().Add(r.ttl)

	ct, err := tx.Exec(ctx, query, id, tokenHash, expiresAt)
	if err != nil {
		return uuid.Nil(), err
	}

	if ct.RowsAffected() == 0 {
		return uuid.Nil(), ErrUserNotFound
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *UserRepository) createUser(
	ctx context.Context,
	tx pgx.Tx,
	u domain.UserCreateDB,
) (uuid.UUID, error) {
	query := `INSERT INTO users (first_name, email, phone_number, password_hash)
		VALUES ($1, $2, $3, $4)
		RETURNING ID`

	var id uuid.UUID
	if err := tx.QueryRow(ctx, query, u.Name, u.Email, u.Phone, u.PasswordHash).
		Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	query = "INSERT INTO accounts (user_id) VALUES ($1)"

	ct, err := tx.Exec(ctx, query, id)
	if err != nil {
		return uuid.Nil(), err
	}

	if ct.RowsAffected() == 0 {
		return uuid.Nil(), ErrUserNotFound
	}

	return id, nil
}

func (r *UserRepository) GetUserByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.UserSafe, error) {
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at, purge_at
		FROM users WHERE id = $1`

	return r.getUserBy(ctx, query, id)
}

func (r *UserRepository) GetUserByPhone(
	ctx context.Context,
	phone string,
) (domain.UserSafe, error) {
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at, purge_at
		FROM users WHERE phone_number = $1`

	return r.getUserBy(ctx, query, phone)
}

func (r *UserRepository) GetUserByEmail(
	ctx context.Context,
	email string,
) (domain.UserSafe, error) {
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at, purge_at
		FROM users WHERE email = $1`

	return r.getUserBy(ctx, query, email)
}

func (r *UserRepository) GetUserByIDPurge(
	ctx context.Context,
	id uuid.UUID,
) (domain.UserSafe, error) {
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at, purge_at
		FROM users WHERE id = $1 AND purge_at IS NULL`

	return r.getUserBy(ctx, query, id)
}

func (r *UserRepository) GetUserByPhonePurge(
	ctx context.Context,
	phone string,
) (domain.UserSafe, error) {
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at, purge_at
		FROM users WHERE phone_number = $1 AND purge_at IS NULL`

	return r.getUserBy(ctx, query, phone)
}

func (r *UserRepository) GetUserByEmailPurge(
	ctx context.Context,
	email string,
) (domain.UserSafe, error) {
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at, purge_at
		FROM users WHERE email = $1 AND purge_at IS NULL`

	return r.getUserBy(ctx, query, email)
}

func (r *UserRepository) getUserBy[T uuid.UUID | string](
	ctx context.Context,
	query string,
	arg T,
) (domain.UserSafe, error) {
	var user domain.UserSafe
	err := r.p.QueryRow(ctx, query, arg).
		Scan(&user.ID, &user.Email, &user.Phone, &user.Name, &user.CreatedAt, &user.UpdatedAt, &user.PurgeAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.UserSafe{}, fmt.Errorf("%w: %v", ErrUserNotFound, err)
		}
		return domain.UserSafe{}, err
	}

	return user, nil
}

func (r *UserRepository) GetUsers(
	ctx context.Context,
	offset, limit uint,
) ([]domain.UserSafe, error) {
	users := make([]domain.UserSafe, 0, limit)

	const query = `SELECT id, first_name, email, phone_number, created_at, updated_at, purge_at
		FROM users ORDER BY id OFFSET $1 LIMIT $2`

	rows, err := r.p.Query(ctx, query, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var user domain.UserSafe

		if err := rows.Scan(
			&user.ID, &user.Name, &user.Email, &user.Phone,
			&user.CreatedAt, &user.UpdatedAt, &user.PurgeAt,
		); err != nil {
			return nil, err
		}

		users = append(users, user)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return users, nil
}

func (r *UserRepository) UpdateUser(
	ctx context.Context,
	id uuid.UUID,
	u domain.UserUpdate,
) error {
	const query = `UPDATE users SET
		first_name = COALESCE($2, first_name), phone_number = COALESCE($3, phone_number), email = COALESCE($4, email)
		WHERE id = $1`

	return r.updateUser(ctx, query, id, u)
}

func (r *UserRepository) UpdateUserPurge(
	ctx context.Context,
	id uuid.UUID,
	u domain.UserUpdate,
) error {
	const query = `UPDATE users SET
		first_name = COALESCE($2, first_name), phone_number = COALESCE($3, phone_number), email = COALESCE($4, email)
		WHERE id = $1 AND purge_at IS NULL`

	return r.updateUser(ctx, query, id, u)
}

func (r *UserRepository) updateUser(
	ctx context.Context,
	query string,
	id uuid.UUID,
	u domain.UserUpdate,
) error {
	ct, err := r.p.Exec(ctx, query, id, u.Name, u.Phone, u.Email)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

func (r *UserRepository) UpdatePassword(
	ctx context.Context,
	id uuid.UUID,
	passwordHash string,
) error {
	const query = "UPDATE users SET password_hash = $1 WHERE id = $2 AND purge_at IS NULL"

	ct, err := r.p.Exec(ctx, query, passwordHash, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

func (r *UserRepository) DeleteUser(ctx context.Context, id uuid.UUID) error {
	const query = "UPDATE users SET purge_at = $2 WHERE id = $1"

	return r.deleteUser(ctx, query, id)
}

func (r *UserRepository) DeleteUserPurge(
	ctx context.Context,
	id uuid.UUID,
) error {
	const query = "UPDATE users SET purge_at = $2 WHERE id = $1 AND purge_at <> NULL"

	return r.deleteUser(ctx, query, id)
}

func (r *UserRepository) deleteUser(
	ctx context.Context,
	query string,
	id uuid.UUID,
) error {
	ct, err := r.p.Exec(ctx, query, id, time.Now().Add(time.Hour*24*15))
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}
