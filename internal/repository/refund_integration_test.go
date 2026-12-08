//go:build integration

package repository

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/domain"
)

func TestRefundOnCancelQueriesAndConstraints(t *testing.T) {
	h := newHarness(t, liveTTL)
	br := NewBookingRepository(h.p)
	rr := NewRefundRepository(h.p)

	u1 := h.client(t)
	u2 := h.client(t)
	_, roomID := setupBookingHotelAndRoom(t, h, 1000, 2)

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u1, 10000); err != nil {
		t.Fatal(err)
	}
	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u2, 10000); err != nil {
		t.Fatal(err)
	}

	b1, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(10),
		CheckOut: futureDate(12),
		Guests:   1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := br.CancelHotelBooking(h.ctx, b1, u1); err != nil {
		t.Fatal(err)
	}

	time.Sleep(5 * time.Millisecond)

	b2, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u2,
		RoomID:   roomID,
		CheckIn:  futureDate(15),
		CheckOut: futureDate(17),
		Guests:   1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := br.CancelHotelBooking(h.ctx, b2, u2); err != nil {
		t.Fatal(err)
	}

	byBooking, err := rr.GetRefundByBookingID(h.ctx, b1)
	if err != nil {
		t.Fatalf("GetRefundByBookingID: %v", err)
	}
	acc1, err := h.r.GetUserAccount(h.ctx, u1)
	if err != nil {
		t.Fatal(err)
	}
	if byBooking.BookingID != b1 || byBooking.AccountID != acc1.ID || byBooking.Amount != 2000 {
		t.Fatalf("unexpected refund: %+v", byBooking)
	}

	got, err := rr.GetRefund(h.ctx, byBooking.ID)
	if err != nil || got.ID != byBooking.ID {
		t.Fatalf("GetRefund = (%+v, %v)", got, err)
	}

	userGot, err := rr.GetUserRefund(h.ctx, byBooking.ID, u1)
	if err != nil || userGot.ID != byBooking.ID {
		t.Fatalf("GetUserRefund = (%+v, %v)", userGot, err)
	}

	if _, err := rr.GetUserRefund(h.ctx, byBooking.ID, u2); !errors.Is(err, ErrRefundNotFound) {
		t.Errorf("other user refund err = %v, want ErrRefundNotFound", err)
	}
	if _, err := rr.GetRefund(h.ctx, uuid.New()); !errors.Is(err, ErrRefundNotFound) {
		t.Errorf("missing refund err = %v, want ErrRefundNotFound", err)
	}
	if _, err := rr.GetRefundByBookingID(h.ctx, uuid.New()); !errors.Is(err, ErrRefundNotFound) {
		t.Errorf("missing booking refund err = %v, want ErrRefundNotFound", err)
	}

	u1List, err := rr.GetRefundsByUserID(h.ctx, u1, 0, 10)
	if err != nil || len(u1List) != 1 || u1List[0].ID != byBooking.ID {
		t.Fatalf("GetRefundsByUserID = (%+v, %v)", u1List, err)
	}

	accList, err := rr.GetRefundsByAccountID(h.ctx, acc1.ID, 0, 10)
	if err != nil || len(accList) != 1 || accList[0].ID != byBooking.ID {
		t.Fatalf("GetRefundsByAccountID = (%+v, %v)", accList, err)
	}

	all, err := rr.GetRefunds(h.ctx, 0, 100)
	if err != nil || len(all) != 2 || all[0].BookingID != b2 || all[1].BookingID != b1 {
		t.Fatalf("GetRefunds = (%+v, %v)", all, err)
	}

	var pgErr *pgconn.PgError
	if _, err := h.p.Exec(
		h.ctx,
		"INSERT INTO refunds (booking_id, account_id, amount) VALUES ($1, $2, 100)",
		b1,
		acc1.ID,
	); !errors.As(err, &pgErr) || pgErr.ConstraintName != "uq_refunds_booking_id" {
		t.Errorf("duplicate booking_id err = %v, want uq_refunds_booking_id", err)
	}

	if _, err := h.p.Exec(
		h.ctx,
		"INSERT INTO refunds (booking_id, account_id, amount) VALUES ($1, $2, 0)",
		uuid.New(),
		acc1.ID,
	); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ck_refunds_amount" {
		t.Errorf("zero amount err = %v, want ck_refunds_amount", err)
	}

	if err := h.r.DeleteUserPurge(h.ctx, u1); err != nil {
		t.Fatal(err)
	}
	if _, err := rr.GetUserRefund(h.ctx, byBooking.ID, u1); !errors.Is(err, ErrRefundNotFound) {
		t.Errorf("deleted owner refund err = %v, want ErrRefundNotFound", err)
	}
}
