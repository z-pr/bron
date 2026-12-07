package repository

import (
	"context"

	"github.com/z-pr/bron/internal/domain"
)

func (r *UserRepository) GetCredentials(
	ctx context.Context,
	unq string,
) (domain.UserCredentials, error) {
	const query = `SELECT id, password_hash
		FROM users
		WHERE (phone_number = $1 OR email = $1) AND purge_at IS NULL`

	var user domain.UserCredentials

	err := r.p.QueryRow(ctx, query, unq).Scan(&user.ID, &user.PasswordHash)
	if err != nil {
		return domain.UserCredentials{}, mapErr(err, ErrUserNotFound)
	}

	return user, nil
}

func (r *UserRepository) GetDeletedCredentials(
	ctx context.Context,
	unq string,
) (domain.UserCredentials, error) {
	const query = `SELECT id, password_hash
		FROM users
		WHERE (phone_number = $1 OR email = $1)
			AND purge_at IS NOT NULL
			AND purge_at > now()`

	var user domain.UserCredentials

	err := r.p.QueryRow(ctx, query, unq).Scan(&user.ID, &user.PasswordHash)
	if err != nil {
		return domain.UserCredentials{}, mapErr(err, ErrUserNotFound)
	}

	return user, nil
}
