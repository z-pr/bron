package repository

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/z-pr/bron/internal/domain"
)

func (r *UserRepository) TopUpAccountBalanceByUserID(
	ctx context.Context,
	userID uuid.UUID,
	amount float64,
) error {
	query := `UPDATE accounts AS a SET balance = a.balance + $2
		FROM users AS u
		WHERE a.user_id = $1
		AND u.id = a.user_id AND u.purge_at IS NULL
		RETURNING a.id`

	tx, err := r.p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accID uuid.UUID
	if err := tx.QueryRow(ctx, query, userID, amount).Scan(&accID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %v", ErrUserNotFound, err)
		}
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
