package service

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type fakeRefundRepo struct {
	refund  domain.Refund
	refunds []domain.Refund
	err     error
}

func (f *fakeRefundRepo) GetUserRefund(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) (domain.Refund, error) {
	return f.refund, f.err
}

func (f *fakeRefundRepo) GetRefund(
	context.Context,
	uuid.UUID,
) (domain.Refund, error) {
	return f.refund, f.err
}

func (f *fakeRefundRepo) GetRefundByBookingID(
	context.Context,
	uuid.UUID,
) (domain.Refund, error) {
	return f.refund, f.err
}

func (f *fakeRefundRepo) GetRefundsByUserID(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
) ([]domain.Refund, error) {
	return f.refunds, f.err
}

func (f *fakeRefundRepo) GetRefundsByAccountID(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
) ([]domain.Refund, error) {
	return f.refunds, f.err
}

func (f *fakeRefundRepo) GetRefunds(
	context.Context,
	uint64,
	uint64,
) ([]domain.Refund, error) {
	return f.refunds, f.err
}

func TestRefundServiceDelegationAndErrors(t *testing.T) {
	id := uuid.New()
	userID := uuid.New()
	bookingID := uuid.New()
	accountID := uuid.New()
	boom := errors.New("boom")

	repo := &fakeRefundRepo{
		refund:  domain.Refund{ID: id, BookingID: bookingID, AccountID: accountID, Amount: 2000},
		refunds: []domain.Refund{{ID: id, BookingID: bookingID, AccountID: accountID, Amount: 2000}},
	}
	svc := NewRefundService(repo)
	ctx := context.Background()

	if got, err := svc.GetUserRefund(ctx, id, userID); err != nil || got.ID != id {
		t.Fatalf("GetUserRefund = (%+v, %v)", got, err)
	}
	if got, err := svc.GetRefund(ctx, id); err != nil || got.ID != id {
		t.Fatalf("GetRefund = (%+v, %v)", got, err)
	}
	if got, err := svc.GetRefundByBookingID(ctx, bookingID); err != nil || got.ID != id {
		t.Fatalf("GetRefundByBookingID = (%+v, %v)", got, err)
	}
	if list, err := svc.GetRefundsByUserID(ctx, userID, 0, 10); err != nil || len(list) != 1 {
		t.Fatalf("GetRefundsByUserID = (%+v, %v)", list, err)
	}
	if list, err := svc.GetRefundsByAccountID(ctx, accountID, 0, 10); err != nil || len(list) != 1 {
		t.Fatalf("GetRefundsByAccountID = (%+v, %v)", list, err)
	}
	if list, err := svc.GetRefunds(ctx, 0, 10); err != nil || len(list) != 1 {
		t.Fatalf("GetRefunds = (%+v, %v)", list, err)
	}

	errSvc := NewRefundService(&fakeRefundRepo{err: boom})
	if _, err := errSvc.GetUserRefund(ctx, id, userID); !errors.Is(err, boom) {
		t.Errorf("GetUserRefund err = %v", err)
	}
	if _, err := errSvc.GetRefund(ctx, id); !errors.Is(err, boom) {
		t.Errorf("GetRefund err = %v", err)
	}
	if _, err := errSvc.GetRefundByBookingID(ctx, bookingID); !errors.Is(err, boom) {
		t.Errorf("GetRefundByBookingID err = %v", err)
	}
	if _, err := errSvc.GetRefundsByUserID(ctx, userID, 0, 10); !errors.Is(err, boom) {
		t.Errorf("GetRefundsByUserID err = %v", err)
	}
	if _, err := errSvc.GetRefundsByAccountID(ctx, accountID, 0, 10); !errors.Is(err, boom) {
		t.Errorf("GetRefundsByAccountID err = %v", err)
	}
	if _, err := errSvc.GetRefunds(ctx, 0, 10); !errors.Is(err, boom) {
		t.Errorf("GetRefunds err = %v", err)
	}
}
