package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/z-pr/bron/internal/domain"
)

func (r *UserRepository) GetCredentialsByEmail(
	ctx context.Context,
	email string,
) (domain.UserCredentials, error) {
	const query = "SELECT id, password_hash FROM users WHERE email = $1 AND purge_at IS NULL"

	return r.getCredentials(ctx, query, email)
}

func (r *UserRepository) GetCredentialsByPhone(
	ctx context.Context,
	phone string,
) (domain.UserCredentials, error) {
	const query = "SELECT id, password_hash FROM users WHERE phone_number = $1 AND purge_at IS NULL"

	return r.getCredentials(ctx, query, phone)
}

func (r *UserRepository) getCredentials(
	ctx context.Context,
	query, arg string,
) (domain.UserCredentials, error) {
	var user domain.UserCredentials
	if err := r.p.QueryRow(ctx, query, arg).
		Scan(&user.ID, &user.PasswordHash); err != nil {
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
