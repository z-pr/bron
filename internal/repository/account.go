package repository

import (
	"context"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

const topUpColumns = "id, account_id, amount, created_at"

func (r *UserRepository) TopUpAccountBalanceByUserID(
	ctx context.Context,
	userID uuid.UUID,
	amount float64,
) error {
	const updateBalance = `UPDATE accounts AS a SET balance = a.balance + $2
		FROM users AS u
		WHERE a.user_id = $1 AND u.id = a.user_id AND u.purge_at IS NULL
		RETURNING a.id`

	tx, err := r.p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var accID uuid.UUID
	if err = tx.QueryRow(ctx, updateBalance, userID, amount).
		Scan(&accID); err != nil {
		return mapErr(err, ErrUserNotFound)
	}

	const insertTopUp = "INSERT INTO top_ups (account_id, amount) VALUES ($1, $2)"

	if _, err := tx.Exec(ctx, insertTopUp, accID, amount); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *UserRepository) GetUserAccount(
	ctx context.Context,
	userID uuid.UUID,
) (domain.AccountSafe, error) {
	const query = `SELECT a.id, a.balance
		FROM accounts AS a
		JOIN users AS u ON a.user_id = u.id
		WHERE a.user_id = $1 AND u.purge_at IS NULL`

	var acc domain.AccountSafe

	err := r.p.QueryRow(ctx, query, userID).Scan(&acc.ID, &acc.Balance)
	if err != nil {
		return domain.AccountSafe{}, mapErr(err, ErrAccountNotFound)
	}

	return acc, nil
}

func (r *UserRepository) GetAccountBalanceByUserID(
	ctx context.Context,
	id uuid.UUID,
) (float64, error) {
	const query = "SELECT balance FROM accounts WHERE user_id = $1"

	var balance float64

	err := r.p.QueryRow(ctx, query, id).Scan(&balance)
	if err != nil {
		return 0, mapErr(err, ErrAccountNotFound)
	}

	return balance, nil
}

func (r *UserRepository) GetAccounts(
	ctx context.Context,
	offset, limit uint64,
) ([]domain.Account, error) {
	accs := make([]domain.Account, 0, limit)

	const query = `SELECT id, user_id, balance
		FROM accounts ORDER BY id OFFSET $1 LIMIT $2`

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

func (r *UserRepository) GetUserTopUp(
	ctx context.Context,
	id, userID uuid.UUID,
) (domain.TopUp, error) {
	const query = `SELECT t.id, t.account_id, t.amount, t.created_at
		FROM top_ups AS t
		JOIN accounts AS a ON t.account_id = a.id
		JOIN users AS u ON a.user_id = u.id
		WHERE t.id = $1 AND a.user_id = $2 AND u.purge_at IS NULL`

	var tp domain.TopUp

	err := r.p.QueryRow(ctx, query, id, userID).Scan(
		&tp.ID,
		&tp.AccountID,
		&tp.Amount,
		&tp.CreatedAt,
	)
	if err != nil {
		return domain.TopUp{}, mapErr(err, ErrTopUpNotFound)
	}

	return tp, nil
}

func (r *UserRepository) GetTopUp(
	ctx context.Context,
	id uuid.UUID,
) (domain.TopUp, error) {
	query := "SELECT " + topUpColumns + " FROM top_ups WHERE id = $1"

	var tp domain.TopUp

	err := r.p.QueryRow(ctx, query, id).Scan(
		&tp.ID,
		&tp.AccountID,
		&tp.Amount,
		&tp.CreatedAt,
	)
	if err != nil {
		return domain.TopUp{}, mapErr(err, ErrTopUpNotFound)
	}

	return tp, nil
}

func (r *UserRepository) GetTopUpsByUserID(
	ctx context.Context,
	userID uuid.UUID,
	offset, limit uint64,
) ([]domain.TopUp, error) {
	const query = `SELECT t.id, t.account_id, t.amount, t.created_at
		FROM top_ups AS t
		JOIN accounts AS a ON t.account_id = a.id
		WHERE a.user_id = $1
		ORDER BY t.created_at DESC
		OFFSET $2 LIMIT $3`

	return r.getTopUps(ctx, query, userID, offset, limit)
}

func (r *UserRepository) GetTopUpsByAccountID(
	ctx context.Context,
	accountID uuid.UUID,
	offset, limit uint64,
) ([]domain.TopUp, error) {
	const query = `SELECT ` + topUpColumns + `
		FROM top_ups
		WHERE account_id = $1
		ORDER BY created_at DESC
		OFFSET $2 LIMIT $3`

	return r.getTopUps(ctx, query, accountID, offset, limit)
}

func (r *UserRepository) getTopUps(
	ctx context.Context,
	query string,
	id uuid.UUID,
	offset, limit uint64,
) ([]domain.TopUp, error) {
	tps := make([]domain.TopUp, 0, limit)

	rows, err := r.p.Query(ctx, query, id, offset, limit)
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
