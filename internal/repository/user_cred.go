package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/z-pr/bron/internal/domain"
)

func (r *UserRepository) GetCredentials(
	ctx context.Context,
	unq string,
) (domain.UserCredentials, error) {
	const query = "SELECT id, password_hash FROM users WHERE (phone_number = $1 OR email = $1) AND purge_at IS NULL"

	var user domain.UserCredentials
	if err := r.p.QueryRow(ctx, query, unq).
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
