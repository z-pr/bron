package service

import (
	"context"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/pkg/validate"
)

type RefundRepository interface {
	GetUserRefund(context.Context, uuid.UUID, uuid.UUID) (domain.Refund, error)
	GetRefund(context.Context, uuid.UUID) (domain.Refund, error)
	GetRefundByBookingID(context.Context, uuid.UUID) (domain.Refund, error)

	GetRefundsByUserID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.Refund, error)

	GetRefundsByAccountID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
	) ([]domain.Refund, error)

	GetRefunds(context.Context, uint64, uint64) ([]domain.Refund, error)
}

type RefundService struct {
	r RefundRepository
}

func NewRefundService(r RefundRepository) RefundService {
	return RefundService{r}
}

func (s *RefundService) GetUserRefund(
	ctx context.Context,
	id, userID uuid.UUID,
) (domain.Refund, error) {
	return s.r.GetUserRefund(ctx, id, userID)
}

func (s *RefundService) GetRefund(
	ctx context.Context,
	id uuid.UUID,
) (domain.Refund, error) {
	return s.r.GetRefund(ctx, id)
}

func (s *RefundService) GetRefundByBookingID(
	ctx context.Context,
	bookingID uuid.UUID,
) (domain.Refund, error) {
	return s.r.GetRefundByBookingID(ctx, bookingID)
}

func (s *RefundService) GetRefundsByUserID(
	ctx context.Context,
	userID uuid.UUID,
	offset, limit uint64,
) ([]domain.Refund, error) {
	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		return nil, validate.Fields(*fe)
	}

	return s.r.GetRefundsByUserID(ctx, userID, offset, limit)
}

func (s *RefundService) GetRefundsByAccountID(
	ctx context.Context,
	accountID uuid.UUID,
	offset, limit uint64,
) ([]domain.Refund, error) {
	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		return nil, validate.Fields(*fe)
	}

	return s.r.GetRefundsByAccountID(ctx, accountID, offset, limit)
}

func (s *RefundService) GetRefunds(
	ctx context.Context,
	offset, limit uint64,
) ([]domain.Refund, error) {
	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		return nil, validate.Fields(*fe)
	}

	return s.r.GetRefunds(ctx, offset, limit)
}
