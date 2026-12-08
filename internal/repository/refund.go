package repository

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

const refundColumns = "r.id, r.booking_id, r.account_id, r.amount, r.created_at"

type RefundRepository struct {
	p *pgxpool.Pool
}

func NewRefundRepository(p *pgxpool.Pool) RefundRepository {
	return RefundRepository{p}
}

func scanRefund(row pgx.Row) (domain.Refund, error) {
	var rf domain.Refund

	if err := row.Scan(
		&rf.ID,
		&rf.BookingID,
		&rf.AccountID,
		&rf.Amount,
		&rf.CreatedAt,
	); err != nil {
		return domain.Refund{}, err
	}

	return rf, nil
}

func (r *RefundRepository) GetUserRefund(
	ctx context.Context,
	id, userID uuid.UUID,
) (domain.Refund, error) {
	const query = "SELECT " + refundColumns + `
		FROM refunds AS r
		JOIN accounts AS a ON r.account_id = a.id
		JOIN users AS u ON a.user_id = u.id
		WHERE r.id = $1 AND a.user_id = $2 AND u.purge_at IS NULL`

	rf, err := scanRefund(r.p.QueryRow(ctx, query, id, userID))
	if err != nil {
		return domain.Refund{}, mapErr(err, ErrRefundNotFound)
	}

	return rf, nil
}

func (r *RefundRepository) GetRefund(
	ctx context.Context,
	id uuid.UUID,
) (domain.Refund, error) {
	const query = "SELECT " + refundColumns + " FROM refunds AS r WHERE r.id = $1"

	rf, err := scanRefund(r.p.QueryRow(ctx, query, id))
	if err != nil {
		return domain.Refund{}, mapErr(err, ErrRefundNotFound)
	}

	return rf, nil
}

func (r *RefundRepository) GetRefundByBookingID(
	ctx context.Context,
	bookingID uuid.UUID,
) (domain.Refund, error) {
	const query = "SELECT " + refundColumns + " FROM refunds AS r WHERE r.booking_id = $1"

	rf, err := scanRefund(r.p.QueryRow(ctx, query, bookingID))
	if err != nil {
		return domain.Refund{}, mapErr(err, ErrRefundNotFound)
	}

	return rf, nil
}

func (r *RefundRepository) GetRefundsByUserID(
	ctx context.Context,
	userID uuid.UUID,
	offset, limit uint64,
) ([]domain.Refund, error) {
	const query = "SELECT " + refundColumns + `
		FROM refunds AS r
		JOIN accounts AS a ON r.account_id = a.id
		WHERE a.user_id = $1
		ORDER BY r.id DESC
		OFFSET $2 LIMIT $3`

	return r.getRefunds(ctx, query, &userID, offset, limit)
}

func (r *RefundRepository) GetRefundsByAccountID(
	ctx context.Context,
	accountID uuid.UUID,
	offset, limit uint64,
) ([]domain.Refund, error) {
	const query = "SELECT " + refundColumns + `
		FROM refunds AS r
		WHERE r.account_id = $1
		ORDER BY r.id DESC
		OFFSET $2 LIMIT $3`

	return r.getRefunds(ctx, query, &accountID, offset, limit)
}

func (r *RefundRepository) GetRefunds(
	ctx context.Context,
	offset, limit uint64,
) ([]domain.Refund, error) {
	const query = "SELECT " + refundColumns + `
		FROM refunds AS r
		ORDER BY r.id DESC
		OFFSET $1 LIMIT $2`

	return r.getRefunds(ctx, query, nil, offset, limit)
}

func (r *RefundRepository) getRefunds(
	ctx context.Context,
	query string,
	filterID *uuid.UUID,
	offset, limit uint64,
) ([]domain.Refund, error) {
	refunds := make([]domain.Refund, 0, limit)

	var (
		rows pgx.Rows
		err  error
	)

	if filterID != nil {
		rows, err = r.p.Query(ctx, query, *filterID, offset, limit)
	} else {
		rows, err = r.p.Query(ctx, query, offset, limit)
	}

	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		rf, err := scanRefund(rows)
		if err != nil {
			return nil, err
		}

		refunds = append(refunds, rf)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return refunds, nil
}
