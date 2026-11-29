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
	u domain.UserCreate,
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
	u domain.UserCreate,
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
	u domain.UserCreate,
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

func (r *UserRepository) GetUserById(
	ctx context.Context,
	id uuid.UUID,
) (domain.User, error) {
	const query = `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE id = $1`

	var user domain.User

	err := r.p.QueryRow(ctx, query, id).Scan(
		&user.Id, &user.Name, &user.Email, &user.Phone, &user.Role,
		&user.PasswordHash, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, fmt.Errorf("%w: %v", ErrUserNotFound, err)
		}
		return domain.User{}, err
	}

	return user, nil
}

func (r *UserRepository) GetUserByPhone(
	ctx context.Context,
	phone string,
) (domain.User, error) {
	const query = `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE phone_number = $1`

	var user domain.User

	err := r.p.QueryRow(ctx, query, phone).Scan(
		&user.Id, &user.Name, &user.Email, &user.Phone, &user.Role,
		&user.PasswordHash, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, fmt.Errorf("%w: %v", ErrUserNotFound, err)
		}
		return domain.User{}, err
	}

	return user, nil
}

func (r *UserRepository) GetUserByEmail(
	ctx context.Context,
	email string,
) (domain.User, error) {
	const query = `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE email = $1`

	var user domain.User

	err := r.p.QueryRow(ctx, query, email).Scan(
		&user.Id, &user.Name, &user.Email, &user.Phone, &user.Role,
		&user.PasswordHash, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, fmt.Errorf("%w: %v", ErrUserNotFound, err)
		}
		return domain.User{}, err
	}

	return user, nil
}

func (r *UserRepository) GetUsers(
	ctx context.Context,
	offset, limit uint,
) ([]domain.User, error) {
	users := make([]domain.User, 0, limit)

	const query = `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users ORDER BY id OFFSET $1 LIMIT $2`

	rows, err := r.p.Query(ctx, query, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var user domain.User

		if err := rows.Scan(
			&user.Id, &user.Name, &user.Email, &user.Phone, &user.Role,
			&user.PasswordHash, &user.CreatedAt, &user.UpdatedAt,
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

func (r *UserRepository) GetIdPasswordHashByEmail(
	ctx context.Context,
	email string,
) (domain.UserIdPasswordHash, error) {
	const query = "SELECT id, password_hash FROM users WHERE email = $1"

	return r.getIdPasswordHash(ctx, query, email)
}

func (r *UserRepository) GetIdPasswordHashByPhone(
	ctx context.Context,
	phone string,
) (domain.UserIdPasswordHash, error) {
	const query = "SELECT id, password_hash FROM users WHERE phone_number = $1"

	return r.getIdPasswordHash(ctx, query, phone)
}

func (r *UserRepository) getIdPasswordHash(
	ctx context.Context,
	query, arg string,
) (domain.UserIdPasswordHash, error) {
	var user domain.UserIdPasswordHash
	if err := r.p.QueryRow(ctx, query, arg).
		Scan(&user.Id, &user.PasswordHash); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.UserIdPasswordHash{}, fmt.Errorf(
				"%w: %v",
				ErrUserNotFound,
				err,
			)
		}
		return domain.UserIdPasswordHash{}, err
	}

	return user, nil
}

func (r *UserRepository) UpdateUser(
	ctx context.Context,
	id uuid.UUID,
	u domain.UserUpdate,
) error {
	const query = `UPDATE users SET first_name = $1, phone_number = $2, email = $3, role = $4 WHERE id = $5`

	ct, err := r.p.Exec(ctx, query, u.Name, u.Phone, u.Email, u.Role, id)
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

func (r *UserRepository) GetAccountBalanceByUserId(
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

		if err := rows.Scan(&a.Id, &a.UserId, &a.Balance); err != nil {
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

func (r *UserRepository) GetTopUpsByUserId(
	ctx context.Context,
	userId uuid.UUID,
	offset, limit uint,
) ([]domain.TopUp, error) {
	tps := make([]domain.TopUp, 0, limit)

	const query = "SELECT * FROM top_ups as t JOIN accounts as a ON t.account_id = a.id WHERE a.user_id = $1 OFFSET $2 LIMIT $3"

	tps, err := r.getTopUps(ctx, query, tps, userId, offset, limit)
	if err != nil {
		return nil, err
	}

	return tps, nil
}

func (r *UserRepository) GetTopUpsByAccountId(
	ctx context.Context,
	accountId uuid.UUID,
	offset, limit uint,
) ([]domain.TopUp, error) {
	tps := make([]domain.TopUp, 0, limit)

	const query = "SELECT * FROM top_ups WHERE account_id = $1 OFFSET $2 LIMIT $3"

	tps, err := r.getTopUps(ctx, query, tps, accountId, offset, limit)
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
			&tp.Id,
			&tp.AccountId,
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
	userId uuid.UUID,
	tokenHash string,
) error {
	const query = "INSERT INTO sessions (user_id, token_hash, expires_at) VALUES ($1, $2, $3)"

	ct, err := r.p.Exec(ctx, query, userId, tokenHash, time.Now().Add(r.ttl))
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
		&session.Id, &session.UserId, &session.TokenHash, &session.CreatedAt, &session.ExpiresAt,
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
	sessId, userId uuid.UUID,
) error {
	const query = "UPDATE sessions SET expires_at = 0 WHERE id = $1 AND user_id = $2"

	ct, err := r.p.Exec(ctx, query, sessId, userId)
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
		WHERE token_hash = $3 AND expires_at > now()
		RETURNING user_id`

	var userId uuid.UUID
	if err := r.p.QueryRow(ctx, query, newTokenHash, time.Now().Add(r.ttl), oldTokenHash).
		Scan(&userId); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil(), fmt.Errorf("%w: %v", ErrSessionNotFound, err)
		}
		return uuid.Nil(), err
	}

	return userId, nil
}

func (r *UserRepository) GetSession(
	ctx context.Context,
	id uuid.UUID,
) (domain.Session, error) {
	const query = "SELECT * FROM sessions WHERE id = $1"

	var session domain.Session
	if err := r.p.QueryRow(ctx, query, id).
		Scan(&session.Id, &session.UserId, &session.TokenHash, &session.CreatedAt, &session.ExpiresAt); err != nil {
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
		Scan(&session.Id, &session.UserId, &session.CreatedAt, &session.ExpiresAt); err != nil {
		return domain.SessionSafe{}, err
	}

	return session, nil
}

func (r *UserRepository) GetUserSessions(
	ctx context.Context,
	userId uuid.UUID,
	offset, limit uint,
) ([]domain.SessionList, error) {
	sess := make([]domain.SessionList, 0, limit)

	const query = "SELECT id, user_id, created_at, expires_at FROM sessions WHERE user_id = $1 OFFSET $2 LIMIT $3"

	rows, err := r.p.Query(ctx, query, userId, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var session domain.SessionList

		if err := rows.Scan(
			&session.Id,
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
