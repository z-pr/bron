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
	query := `INSERT INTO users (first_name, email, phone_number, role, password_hash)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING ID`

	var id uuid.UUID
	if err := tx.QueryRow(ctx, query, u.Name, u.Email, u.Phone, u.Role, u.PasswordHash).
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
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at
		FROM users WHERE id = $1`

	return r.getUserBy(ctx, query, id)
}

func (r *UserRepository) GetUserByPhone(
	ctx context.Context,
	phone string,
) (domain.UserSafe, error) {
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at
		FROM users WHERE phone_number = $1`

	return r.getUserBy(ctx, query, phone)
}

func (r *UserRepository) GetUserByEmail(
	ctx context.Context,
	email string,
) (domain.UserSafe, error) {
	const query = `SELECT id, email, phone_number, first_name, created_at, updated_at
		FROM users WHERE email = $1`

	return r.getUserBy(ctx, query, email)
}

func (r *UserRepository) getUserBy[T uuid.UUID | string](
	ctx context.Context,
	query string,
	arg T,
) (domain.UserSafe, error) {
	var user domain.UserSafe
	err := r.p.QueryRow(ctx, query, arg).
		Scan(&user.ID, &user.Email, &user.Phone, &user.Name, &user.CreatedAt, &user.UpdatedAt)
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

	const query = `SELECT id, first_name, email, phone_number, created_at, updated_at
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
			&user.CreatedAt, &user.UpdatedAt,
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

func (r *UserRepository) GetCredentialsByEmail(
	ctx context.Context,
	email string,
) (domain.UserCredentials, error) {
	const query = "SELECT id, password_hash, role FROM users WHERE email = $1"

	return r.getCredentials(ctx, query, email)
}

func (r *UserRepository) GetCredentialsByPhone(
	ctx context.Context,
	phone string,
) (domain.UserCredentials, error) {
	const query = "SELECT id, password_hash, role FROM users WHERE phone_number = $1"

	return r.getCredentials(ctx, query, phone)
}

func (r *UserRepository) getCredentials(
	ctx context.Context,
	query, arg string,
) (domain.UserCredentials, error) {
	var user domain.UserCredentials
	if err := r.p.QueryRow(ctx, query, arg).
		Scan(&user.ID, &user.PasswordHash, &user.Role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.UserCredentials{}, fmt.Errorf(
				"%w: %v",
				ErrUserNotFound,
				err,
			)
		}
		return domain.UserCredentials{}, err
	}

	return user, nil
}

func (r *UserRepository) UpdateUser(
	ctx context.Context,
	id uuid.UUID,
	u domain.UserUpdate,
) error {
	const query = "UPDATE users SET first_name = $1, phone_number = $2, email = $3 WHERE id = $5"

	ct, err := r.p.Exec(ctx, query, u.Name, u.Phone, u.Email, id)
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
	const query = "UPDATE users SET password_hash = $1 WHERE id = $2"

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
	const query = "DELETE FROM users WHERE id = $1"

	ct, err := r.p.Exec(ctx, query, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

func (r *UserRepository) TopUpAccountBalanceByUserID(
	ctx context.Context,
	userID uuid.UUID,
	amount float64,
) error {
	query := `UPDATE accounts SET balance = balance + $2
		WHERE user_id = $1
		RETURNING id`

	tx, err := r.p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accID uuid.UUID
	if err := tx.QueryRow(ctx, query, userID, amount).Scan(&accID); err != nil {
		return err
	}

	query = "INSERT INTO top_ups (account_id, amount) VALUES ($1, $2)"

	if _, err := tx.Exec(ctx, query, accID, amount); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *UserRepository) GetAccountBalanceByUserID(
	ctx context.Context,
	id uuid.UUID,
) (float64, error) {
	const query = "SELECT balance FROM accounts WHERE user_id = $1"

	var balance float64
	if err := r.p.QueryRow(ctx, query, id).Scan(&balance); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, fmt.Errorf("%w: %v", ErrUserNotFound, err)
		}
		return 0, err
	}

	return balance, nil
}

func (r *UserRepository) GetAccounts(
	ctx context.Context,
	offset, limit uint,
) ([]domain.Account, error) {
	accs := make([]domain.Account, 0, limit)

	const query = "SELECT * FROM accounts ORDER BY id OFFSET $1 LIMIT $2"

	rows, err := r.p.Query(ctx, query, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var a domain.Account

		if err := rows.Scan(&a.ID, &a.UserID, &a.Balance); err != nil {
			return nil, err
		}

		accs = append(accs, a)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return accs, nil
}

func (r *UserRepository) GetTopUp(
	ctx context.Context,
	id uuid.UUID,
) (domain.TopUp, error) {
	const query = "SELECT * FROM top_ups WHERE id = $1"

	var tp domain.TopUp
	if err := r.p.QueryRow(ctx, query, id).Scan(&tp); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TopUp{}, fmt.Errorf("%w: %v", ErrUserNotFound, err)
		}
		return domain.TopUp{}, err
	}

	return tp, nil
}

func (r *UserRepository) GetTopUpsByUserID(
	ctx context.Context,
	userID uuid.UUID,
	offset, limit uint,
) ([]domain.TopUp, error) {
	tps := make([]domain.TopUp, 0, limit)

	const query = "SELECT * FROM top_ups as t JOIN accounts as a ON t.account_id = a.id WHERE a.user_id = $1 OFFSET $2 LIMIT $3"

	tps, err := r.getTopUps(ctx, query, tps, userID, offset, limit)
	if err != nil {
		return nil, err
	}

	return tps, nil
}

func (r *UserRepository) GetTopUpsByAccountID(
	ctx context.Context,
	accountID uuid.UUID,
	offset, limit uint,
) ([]domain.TopUp, error) {
	tps := make([]domain.TopUp, 0, limit)

	const query = "SELECT * FROM top_ups WHERE account_id = $1 OFFSET $2 LIMIT $3"

	tps, err := r.getTopUps(ctx, query, tps, accountID, offset, limit)
	if err != nil {
		return nil, err
	}

	return tps, nil
}

func (r *UserRepository) getTopUps(
	ctx context.Context,
	query string,
	tps []domain.TopUp,
	args ...any,
) ([]domain.TopUp, error) {
	rows, err := r.p.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var tp domain.TopUp

		if err := rows.Scan(
			&tp.ID,
			&tp.AccountID,
			&tp.Amount,
			&tp.CreatedAt,
		); err != nil {
			return nil, err
		}

		tps = append(tps, tp)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tps, nil
}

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

func (r *UserRepository) RevokeSession(
	ctx context.Context,
	sessID, userID uuid.UUID,
) error {
	const query = "UPDATE sessions SET expires_at = 0 WHERE id = $1 AND user_id = $2"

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
) (domain.SessionOwner, error) {
	const query = `UPDATE sessions SET token_hash = $1, expires_at = $2
		WHERE token_hash = $3 AND expires_at > now()
		RETURNING user_id, (SELECT role FROM users WHERE id = sessions.user_id)`

	var owner domain.SessionOwner
	if err := r.p.QueryRow(ctx, query, newTokenHash, time.Now().Add(r.ttl), oldTokenHash).
		Scan(&owner.ID, &owner.Role); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.SessionOwner{}, fmt.Errorf(
				"%w: %v",
				ErrSessionNotFound,
				err,
			)
		}
		return domain.SessionOwner{}, err
	}

	return owner, nil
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
