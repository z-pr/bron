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

var ErrNotFound = errors.New("user not found")

type UserRepository struct {
	p *pgxpool.Pool
}

func NewUserRepository(p *pgxpool.Pool) UserRepository {
	return UserRepository{p}
}

func (r *UserRepository) CreateUser(ctx context.Context, u domain.UserCreate) error {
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

func (r *UserRepository) CreateUserWithSession(ctx context.Context, u domain.UserCreate, tokenHash string) (uuid.UUID, error) {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	defer tx.Rollback(ctx)

	id, err := r.createUser(ctx, tx, u)
	if err != nil {
		return uuid.Nil(), err
	}

	query := `INSERT INTO sessions (user_id, token_hash, expires_at)
		VALUES ($1, $2, $3)
		RETURNING id`

	expiresAt := time.Now().Add(time.Hour * 240)

	if err := tx.QueryRow(ctx, query, id, tokenHash, expiresAt).Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *UserRepository) createUser(ctx context.Context, tx pgx.Tx, u domain.UserCreate) (uuid.UUID, error) {
	query := `INSERT INTO users (first_name, email, phone_number, role, password_hash)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING ID`

	var id uuid.UUID
	if err := tx.QueryRow(ctx, query, u.Name, u.Email, u.Phone, u.Role, u.PasswordHash).Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	query = "INSERT INTO accounts (user_id) VALUES $1"

	ct, err := tx.Exec(ctx, query, id)
	if err != nil {
		return uuid.Nil(), err
	}

	if ct.RowsAffected() == 0 {
		return uuid.Nil(), ErrNotFound
	}

	return id, nil
}

func (r *UserRepository) GetUserById(ctx context.Context, id uuid.UUID) (domain.User, error) {
	query := `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE id = $1`

	var user domain.User

	err := r.p.QueryRow(ctx, query, id).Scan(
		&user.Id, &user.Name, &user.Email, &user.Phone, &user.Role,
		&user.PasswordHash, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return domain.User{}, err
	}

	return user, nil
}

func (r *UserRepository) GetUserByPhone(ctx context.Context, phone string) (domain.User, error) {
	query := `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE phone_number = $1`

	var user domain.User

	err := r.p.QueryRow(ctx, query, phone).Scan(
		&user.Id, &user.Name, &user.Email, &user.Phone, &user.Role,
		&user.PasswordHash, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return domain.User{}, err
	}

	return user, nil
}

func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	query := `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE email = $1`

	var user domain.User

	err := r.p.QueryRow(ctx, query, email).Scan(
		&user.Id, &user.Name, &user.Email, &user.Phone, &user.Role,
		&user.PasswordHash, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.User{}, fmt.Errorf("%w: %v", ErrNotFound, err)
		}
		return domain.User{}, err
	}

	return user, nil
}

func (r *UserRepository) GetUsers(ctx context.Context, offset, limit uint) ([]domain.User, error) {
	users := make([]domain.User, 0, limit)

	query := `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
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

func (r *UserRepository) UpdateUser(ctx context.Context, id uuid.UUID, u domain.UserUpdate) error {
	query := `UPDATE users SET first_name = $1, phone_number = $2, email = $3, role = $4 WHERE id = $5`

	ct, err := r.p.Exec(ctx, query, u.Name, u.Phone, u.Email, u.Role, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *UserRepository) UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	query := "UPDATE users SET password_hash = $1 WHERE id = $2"

	ct, err := r.p.Exec(ctx, query, passwordHash, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *UserRepository) DeleteUser(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM users WHERE id = $1`

	ct, err := r.p.Exec(ctx, query, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (r *UserRepository) GetAccountBalanceByUserId(ctx context.Context, id uuid.UUID) (float64, error) {
	query := "SELECT balance FROM accounts WHERE user_id = $1"

	var balance float64
	if err := r.p.QueryRow(ctx, query, id).Scan(&balance); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, fmt.Errorf("%w: %s", ErrNotFound, err)
		}
		return 0, err
	}

	return balance, nil
}

func (r *UserRepository) GetAccounts(ctx context.Context, offset, limit uint) ([]domain.Account, error) {
	accs := make([]domain.Account, 0, limit)

	query := "SELECT * FROM accounts ORDER BY id OFFSET $1 LIMIT $2"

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

func (r *UserRepository) GetTopUp(ctx context.Context, id uuid.UUID) (domain.TopUp, error) {
	query := "SELECT * FROM top_ups WHERE id = $1"

	var tp domain.TopUp
	if err := r.p.QueryRow(ctx, query, id).Scan(&tp); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.TopUp{}, fmt.Errorf("%w: %s", ErrNotFound, err)
		}
		return domain.TopUp{}, err
	}

	return tp, nil
}

func (r *UserRepository) GetTopUpsByUserId(ctx context.Context, userId uuid.UUID, offset, limit uint) ([]domain.TopUp, error) {
	tps := make([]domain.TopUp, 0, limit)

	query := "SELECT * FROM top_ups as t JOIN accounts as a ON t.account_id = a.id WHERE a.user_id = $1 OFFSET $2 LIMIT $3"

	tps, err := r.getTopUps(ctx, query, tps, userId, offset, limit)
	if err != nil {
		return nil, err
	}

	return tps, nil
}

func (r *UserRepository) GetTopUpsByAccountId(ctx context.Context, accountId uuid.UUID, offset, limit uint) ([]domain.TopUp, error) {
	tps := make([]domain.TopUp, 0, limit)

	query := "SELECT * FROM top_ups WHERE account_id = $1 OFFSET $2 LIMIT $3"

	tps, err := r.getTopUps(ctx, query, tps, accountId, offset, limit)
	if err != nil {
		return nil, err
	}

	return tps, nil
}

func (r *UserRepository) getTopUps(ctx context.Context, query string, tps []domain.TopUp, args ...any) ([]domain.TopUp, error) {
	rows, err := r.p.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var tp domain.TopUp

		if err := rows.Scan(&tp.Id, &tp.AccountId, &tp.Amount, &tp.CreatedAt); err != nil {
			return nil, err
		}

		tps = append(tps, tp)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tps, nil
}
