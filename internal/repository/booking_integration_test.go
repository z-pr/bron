//go:build integration

package repository

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/pkg/xtime"
)

func futureDate(daysAhead int) xtime.Date {
	return xtime.TodayUTC().AddDays(daysAhead)
}

func setupBookingHotelAndRoom(
	t *testing.T,
	h harness,
	nightPrice float64,
	maxPersons int16,
) (uuid.UUID, uuid.UUID) {
	t.Helper()

	hr := NewHotelRepository(h.p)
	staffID := h.employee(t, domain.RoleManager)

	hotelID, err := hr.CreateHotel(h.ctx, domain.HotelCreate{
		Name:      "Booking Hotel",
		Country:   "Russia",
		City:      "Moscow",
		Address:   "Tverskaya 1",
		CreatedBy: staffID,
	})
	if err != nil {
		t.Fatal(err)
	}

	classID, err := hr.CreateRoomClass(h.ctx, hotelID, staffID, "Standard")
	if err != nil {
		t.Fatal(err)
	}

	roomID, err := hr.CreateRoom(h.ctx, domain.HotelRoomCreate{
		HotelID:    hotelID,
		ClassID:    classID,
		Name:       "101",
		MaxPersons: maxPersons,
		NightPrice: nightPrice,
		CreatedBy:  staffID,
	})
	if err != nil {
		t.Fatal(err)
	}

	return hotelID, roomID
}

func TestCreateHotelBookingPricingOverlapAndGuards(t *testing.T) {
	h := newHarness(t, liveTTL)
	br := NewBookingRepository(h.p)
	hr := NewHotelRepository(h.p)

	u1 := h.client(t)
	u2 := h.client(t)
	_, roomID := setupBookingHotelAndRoom(t, h, 1000, 2)

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u1, 5000); err != nil {
		t.Fatal(err)
	}
	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u2, 5000); err != nil {
		t.Fatal(err)
	}

	in1 := futureDate(10)
	out1 := futureDate(12)

	b1, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  in1,
		CheckOut: out1,
		Guests:   2,
	})
	if err != nil {
		t.Fatalf("CreateHotelBooking: %v", err)
	}

	got, err := br.GetUserHotelBookingByID(h.ctx, b1, u1)
	if err != nil {
		t.Fatalf("GetUserHotelBookingByID: %v", err)
	}
	if got.Status != domain.BookingConfirmed ||
		got.Kind != domain.BookingHotel ||
		got.NightPrice != 1000 ||
		got.ServiceFee != 100 ||
		got.TotalPrice != 2100 ||
		got.Guests != 2 {
		t.Fatalf("unexpected booking: %+v", got)
	}

	bal1, err := h.r.GetAccountBalanceByUserID(h.ctx, u1)
	if err != nil || bal1 != 2900 {
		t.Fatalf("u1 balance = (%v, %v), want 2900", bal1, err)
	}

	if err := hr.UpdateRoom(h.ctx, roomID, got.HotelID, domain.HotelRoomUpdate{
		NightPrice: domain.Some(3000.0),
	}); err != nil {
		t.Fatal(err)
	}
	gotAgain, err := br.GetHotelBookingByID(h.ctx, b1)
	if err != nil || gotAgain.NightPrice != 1000 {
		t.Fatalf("night_price snapshot broken: %+v, err=%v", gotAgain, err)
	}
	if err := hr.UpdateRoom(h.ctx, roomID, got.HotelID, domain.HotelRoomUpdate{
		NightPrice: domain.Some(1000.0),
	}); err != nil {
		t.Fatal(err)
	}

	_, err = br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u2,
		RoomID:   roomID,
		CheckIn:  futureDate(11),
		CheckOut: futureDate(13),
		Guests:   1,
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23P01" ||
		pgErr.ConstraintName != "ex_hotel_bookings_room_dates" {
		t.Fatalf(
			"overlapping err = %v, want PgError 23P01 ex_hotel_bookings_room_dates",
			err,
		)
	}
	bal2, err := h.r.GetAccountBalanceByUserID(h.ctx, u2)
	if err != nil || bal2 != 5000 {
		t.Fatalf("u2 balance changed after failed overlap: %v", bal2)
	}

	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u2,
		RoomID:   roomID,
		CheckIn:  out1,
		CheckOut: futureDate(14),
		Guests:   1,
	}); err != nil {
		t.Fatalf("back-to-back booking failed: %v", err)
	}

	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(20),
		CheckOut: futureDate(24),
		Guests:   1,
	}); !errors.Is(err, ErrInsufficientFunds) {
		t.Errorf("insufficient funds err = %v, want ErrInsufficientFunds", err)
	}

	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(20),
		CheckOut: futureDate(21),
		Guests:   3,
	}); !errors.Is(err, ErrGuestsExceedCapacity) {
		t.Errorf("guests exceed err = %v, want ErrGuestsExceedCapacity", err)
	}

	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(20),
		CheckOut: futureDate(20),
		Guests:   1,
	}); !errors.Is(err, ErrInvalidBookingDates) {
		t.Errorf("invalid dates err = %v, want ErrInvalidBookingDates", err)
	}

	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   uuid.New(),
		CheckIn:  futureDate(20),
		CheckOut: futureDate(21),
		Guests:   1,
	}); !errors.Is(err, ErrHotelRoomNotFound) {
		t.Errorf("missing room err = %v, want ErrHotelRoomNotFound", err)
	}

	if err := hr.SetRoomStatus(
		h.ctx,
		roomID,
		got.HotelID,
		domain.RoomUnavailable,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(20),
		CheckOut: futureDate(21),
		Guests:   1,
	}); !errors.Is(err, ErrHotelRoomUnavailable) {
		t.Errorf("unavailable room err = %v, want ErrHotelRoomUnavailable", err)
	}
	if err := hr.SetRoomStatus(
		h.ctx,
		roomID,
		got.HotelID,
		domain.RoomActive,
	); err != nil {
		t.Fatal(err)
	}

	if err := hr.SetHotelStatus(
		h.ctx,
		got.HotelID,
		domain.HotelArchived,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(20),
		CheckOut: futureDate(21),
		Guests:   1,
	}); !errors.Is(err, ErrHotelRoomUnavailable) {
		t.Errorf("archived hotel err = %v, want ErrHotelRoomUnavailable", err)
	}

	if err := h.r.DeleteUserPurge(h.ctx, u1); err != nil {
		t.Fatal(err)
	}
	if err := hr.SetHotelStatus(
		h.ctx,
		got.HotelID,
		domain.HotelActive,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(20),
		CheckOut: futureDate(21),
		Guests:   1,
	}); !errors.Is(err, ErrUserNotFound) {
		t.Errorf("deleted user err = %v, want ErrUserNotFound", err)
	}
}

func TestCancelAndCompleteHotelBooking(t *testing.T) {
	h := newHarness(t, liveTTL)
	br := NewBookingRepository(h.p)

	u1 := h.client(t)
	u2 := h.client(t)
	_, roomID := setupBookingHotelAndRoom(t, h, 1000, 2)

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u1, 5000); err != nil {
		t.Fatal(err)
	}
	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u2, 5000); err != nil {
		t.Fatal(err)
	}

	bFuture, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(5),
		CheckOut: futureDate(7),
		Guests:   1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := br.CancelHotelBooking(
		h.ctx,
		bFuture,
		u2,
	); !errors.Is(
		err,
		ErrBookingNotFound,
	) {
		t.Errorf("other user cancel err = %v, want ErrBookingNotFound", err)
	}

	if err := br.CancelHotelBooking(h.ctx, bFuture, u1); err != nil {
		t.Fatalf("CancelHotelBooking: %v", err)
	}

	got, err := br.GetHotelBookingByID(h.ctx, bFuture)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.BookingCancelled || !got.CancelledAt.Valid {
		t.Fatalf("unexpected cancelled booking: %+v", got)
	}

	bal, err := h.r.GetAccountBalanceByUserID(h.ctx, u1)
	if err != nil || bal != 4900 {
		t.Fatalf(
			"balance after cancel = (%v, %v), want 4900 (5%% service fee retained)",
			bal,
			err,
		)
	}

	if err := br.CancelHotelBooking(
		h.ctx,
		bFuture,
		u1,
	); !errors.Is(
		err,
		ErrBookingCannotCancel,
	) {
		t.Errorf("double cancel err = %v, want ErrBookingCannotCancel", err)
	}

	if _, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u2,
		RoomID:   roomID,
		CheckIn:  futureDate(5),
		CheckOut: futureDate(7),
		Guests:   1,
	}); err != nil {
		t.Fatalf("rebook freed dates failed: %v", err)
	}

	bToday, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   roomID,
		CheckIn:  futureDate(0),
		CheckOut: futureDate(2),
		Guests:   1,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := br.CancelHotelBooking(
		h.ctx,
		bToday,
		u1,
	); !errors.Is(
		err,
		ErrBookingCannotCancel,
	) {
		t.Errorf(
			"same-day check_in cancel err = %v, want ErrBookingCannotCancel",
			err,
		)
	}

	if err := br.CompleteHotelBooking(h.ctx, bToday); err != nil {
		t.Fatalf("CompleteHotelBooking: %v", err)
	}
	if err := br.CompleteHotelBooking(
		h.ctx,
		bToday,
	); !errors.Is(
		err,
		ErrBookingCannotComplete,
	) {
		t.Errorf("double complete err = %v, want ErrBookingCannotComplete", err)
	}
	if err := br.CompleteHotelBooking(
		h.ctx,
		uuid.New(),
	); !errors.Is(
		err,
		ErrBookingNotFound,
	) {
		t.Errorf("missing complete err = %v, want ErrBookingNotFound", err)
	}
	if err := br.CancelHotelBooking(
		h.ctx,
		bToday,
		u1,
	); !errors.Is(
		err,
		ErrBookingCannotCancel,
	) {
		t.Errorf("cancel completed err = %v, want ErrBookingCannotCancel", err)
	}
}

func TestBookingQueries(t *testing.T) {
	h := newHarness(t, liveTTL)
	br := NewBookingRepository(h.p)

	u1 := h.client(t)
	u2 := h.client(t)
	hotel1, room1 := setupBookingHotelAndRoom(t, h, 1000, 2)
	hotel2, room2 := setupBookingHotelAndRoom(t, h, 2000, 2)

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u1, 20000); err != nil {
		t.Fatal(err)
	}
	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u2, 20000); err != nil {
		t.Fatal(err)
	}

	b1, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u1,
		RoomID:   room1,
		CheckIn:  futureDate(10),
		CheckOut: futureDate(11),
		Guests:   1,
	})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)

	b2, err := br.CreateHotelBooking(h.ctx, domain.HotelBookingCreate{
		UserID:   u2,
		RoomID:   room2,
		CheckIn:  futureDate(10),
		CheckOut: futureDate(11),
		Guests:   1,
	})
	if err != nil {
		t.Fatal(err)
	}

	u1List, err := br.GetUserBookings(h.ctx, u1, 0, 100, domain.BookingFilter{})
	if err != nil || len(u1List) != 1 || u1List[0].ID != b1 {
		t.Fatalf("GetUserBookings = (%+v, %v)", u1List, err)
	}

	all, err := br.GetBookings(h.ctx, 0, 100, domain.BookingFilter{})
	if err != nil || len(all) != 2 || all[0].ID != b2 || all[1].ID != b1 {
		t.Fatalf("GetBookings = (%+v, %v)", all, err)
	}

	byHotel, err := br.GetHotelBookingsByHotelID(h.ctx, hotel1, 0, 100, nil)
	if err != nil || len(byHotel) != 1 || byHotel[0].ID != b1 {
		t.Fatalf("GetHotelBookingsByHotelID = (%+v, %v)", byHotel, err)
	}

	byRoom, err := br.GetHotelBookingsByRoomID(
		h.ctx,
		room2,
		0,
		100,
		[]domain.BookingStatus{domain.BookingConfirmed},
	)
	if err != nil || len(byRoom) != 1 || byRoom[0].HotelID != hotel2 {
		t.Fatalf("GetHotelBookingsByRoomID = (%+v, %v)", byRoom, err)
	}
}

func TestCompleteExpiredHotelBookings(t *testing.T) {
	h := newHarness(t, liveTTL)
	br := NewBookingRepository(h.p)

	u := h.client(t)
	_, roomID := setupBookingHotelAndRoom(t, h, 1000, 2)

	if err := h.r.TopUpAccountBalanceByUserID(h.ctx, u, 50000); err != nil {
		t.Fatal(err)
	}

	pastConfirmed, err := br.CreateHotelBooking(
		h.ctx,
		domain.HotelBookingCreate{
			UserID:   u,
			RoomID:   roomID,
			CheckIn:  futureDate(-3),
			CheckOut: futureDate(0),
			Guests:   1,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	futureConfirmed, err := br.CreateHotelBooking(
		h.ctx,
		domain.HotelBookingCreate{
			UserID:   u,
			RoomID:   roomID,
			CheckIn:  futureDate(5),
			CheckOut: futureDate(7),
			Guests:   1,
		},
	)
	if err != nil {
		t.Fatal(err)
	}

	pastCancelled, err := br.CreateHotelBooking(
		h.ctx,
		domain.HotelBookingCreate{
			UserID:   u,
			RoomID:   roomID,
			CheckIn:  futureDate(10),
			CheckOut: futureDate(12),
			Guests:   1,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := br.CancelHotelBooking(h.ctx, pastCancelled, u); err != nil {
		t.Fatal(err)
	}
	if _, err := h.p.Exec(
		h.ctx,
		"UPDATE hotel_bookings SET check_in = CURRENT_DATE - 5, check_out = CURRENT_DATE - 3 WHERE booking_id = $1",
		pastCancelled,
	); err != nil {
		t.Fatal(err)
	}

	affected, err := br.CompleteExpiredHotelBookings(h.ctx)
	if err != nil {
		t.Fatalf("CompleteExpiredHotelBookings: %v", err)
	}
	if affected != 1 {
		t.Fatalf("affected = %d, want 1", affected)
	}

	gotPast, err := br.GetHotelBookingByID(h.ctx, pastConfirmed)
	if err != nil {
		t.Fatal(err)
	}
	if gotPast.Status != domain.BookingCompleted {
		t.Errorf("pastConfirmed status = %q, want completed", gotPast.Status)
	}

	gotFuture, err := br.GetHotelBookingByID(h.ctx, futureConfirmed)
	if err != nil {
		t.Fatal(err)
	}
	if gotFuture.Status != domain.BookingConfirmed {
		t.Errorf(
			"futureConfirmed status = %q, want confirmed",
			gotFuture.Status,
		)
	}

	gotCancelled, err := br.GetHotelBookingByID(h.ctx, pastCancelled)
	if err != nil {
		t.Fatal(err)
	}
	if gotCancelled.Status != domain.BookingCancelled {
		t.Errorf(
			"pastCancelled status = %q, want cancelled",
			gotCancelled.Status,
		)
	}
}
