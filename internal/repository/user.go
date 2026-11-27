package repository

import (
	"context"
	"errors"
	"fmt"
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

func (s *UserRepository) CreateUser(ctx context.Context, u domain.UserCreate) (uuid.UUID, error) {
	query := `INSERT INTO users (first_name, email, phone_number, role, password_hash)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`

	var id uuid.UUID
	if err := s.p.QueryRow(ctx, query, u.Name, u.Email, u.Phone, u.Role, u.PasswordHash).Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (s *UserRepository) GetUserById(ctx context.Context, id uuid.UUID) (domain.User, error) {
	query := `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE id = $1`

	var user domain.User

	err := s.p.QueryRow(ctx, query, id).Scan(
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

func (s *UserRepository) GetUserByPhone(ctx context.Context, phone string) (domain.User, error) {
	query := `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE phone_number = $1`

	var user domain.User

	err := s.p.QueryRow(ctx, query, phone).Scan(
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

func (s *UserRepository) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	query := `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users WHERE email = $1`

	var user domain.User

	err := s.p.QueryRow(ctx, query, email).Scan(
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

func (s *UserRepository) GetUsers(ctx context.Context, offset, limit uint) ([]domain.User, error) {
	users := make([]domain.User, 0, limit)

	query := `SELECT id, first_name, email, phone_number, role, password_hash, created_at, updated_at
		FROM users ORDER BY id OFFSET $1 LIMIT $2`

	rows, err := s.p.Query(ctx, query, offset, limit)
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

func (s *UserRepository) UpdateUser(ctx context.Context, id uuid.UUID, u domain.UserUpdate) error {
	query := `UPDATE users SET first_name = $1, phone_number = $2, email = $3, role = $4 WHERE id = $5`

	ct, err := s.p.Exec(ctx, query, u.Name, u.Phone, u.Email, u.Role, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *UserRepository) UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string) error {
	query := "UPDATE users SET password_hash = $1 WHERE id = $2"

	ct, err := s.p.Exec(ctx, query, passwordHash, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *UserRepository) DeleteUser(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM users WHERE id = $1`

	ct, err := s.p.Exec(ctx, query, id)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrNotFound
	}

	return nil
}
