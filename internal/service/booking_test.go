package service

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type fakeBookingRepo struct {
	createID    uuid.UUID
	createErr   error
	gotCreate   domain.HotelBookingCreate
	cancelErr   error
	completeErr error
	bookings    []domain.Booking
	listErr     error
	hb          domain.HotelBooking
	hbErr       error
	hbs         []domain.HotelBooking
	hbsErr      error
}

func (f *fakeBookingRepo) CreateHotelBooking(
	_ context.Context,
	c domain.HotelBookingCreate,
) (uuid.UUID, error) {
	f.gotCreate = c
	return f.createID, f.createErr
}

func (f *fakeBookingRepo) CancelHotelBooking(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) error {
	return f.cancelErr
}

func (f *fakeBookingRepo) CompleteHotelBooking(
	context.Context,
	uuid.UUID,
) error {
	return f.completeErr
}

func (f *fakeBookingRepo) GetUserBookings(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
	domain.BookingFilter,
) ([]domain.Booking, error) {
	return f.bookings, f.listErr
}

func (f *fakeBookingRepo) GetBookings(
	context.Context,
	uint64,
	uint64,
	domain.BookingFilter,
) ([]domain.Booking, error) {
	return f.bookings, f.listErr
}

func (f *fakeBookingRepo) GetUserHotelBookingByID(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) (domain.HotelBooking, error) {
	return f.hb, f.hbErr
}

func (f *fakeBookingRepo) GetHotelBookingByID(
	context.Context,
	uuid.UUID,
) (domain.HotelBooking, error) {
	return f.hb, f.hbErr
}

func (f *fakeBookingRepo) GetHotelBookingsByHotelID(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
	[]domain.BookingStatus,
) ([]domain.HotelBooking, error) {
	return f.hbs, f.hbsErr
}

func (f *fakeBookingRepo) GetHotelBookingsByRoomID(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
	[]domain.BookingStatus,
) ([]domain.HotelBooking, error) {
	return f.hbs, f.hbsErr
}

func TestBookingServiceDelegationAndErrors(t *testing.T) {
	id := uuid.New()
	userID := uuid.New()
	hotelID := uuid.New()
	roomID := uuid.New()
	boom := errors.New("boom")

	repo := &fakeBookingRepo{
		createID: id,
		bookings: []domain.Booking{{ID: id, UserID: userID}},
		hb:       domain.HotelBooking{Booking: domain.Booking{ID: id}, HotelID: hotelID, RoomID: roomID},
		hbs:      []domain.HotelBooking{{Booking: domain.Booking{ID: id}, HotelID: hotelID, RoomID: roomID}},
	}
	svc := NewBookingService(repo)
	ctx := context.Background()

	now := time.Now().UTC()
	checkIn := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, 1)
	checkOut := checkIn.AddDate(0, 0, 2)

	gotID, err := svc.CreateHotelBooking(ctx, domain.HotelBookingCreate{
		UserID:   userID,
		RoomID:   roomID,
		CheckIn:  checkIn,
		CheckOut: checkOut,
		Guests:   2,
	})
	if err != nil || gotID != id || repo.gotCreate.UserID != userID {
		t.Fatalf("CreateHotelBooking = (%s, %v)", gotID, err)
	}

	if err := svc.CancelHotelBooking(ctx, id, userID); err != nil {
		t.Fatalf("CancelHotelBooking: %v", err)
	}
	if err := svc.CompleteHotelBooking(ctx, id); err != nil {
		t.Fatalf("CompleteHotelBooking: %v", err)
	}

	if list, err := svc.GetUserBookings(ctx, userID, 0, 10, domain.BookingFilter{}); err != nil || len(list) != 1 {
		t.Fatalf("GetUserBookings = (%+v, %v)", list, err)
	}
	if list, err := svc.GetBookings(ctx, 0, 10, domain.BookingFilter{}); err != nil || len(list) != 1 {
		t.Fatalf("GetBookings = (%+v, %v)", list, err)
	}
	if got, err := svc.GetUserHotelBookingByID(ctx, id, userID); err != nil || got.ID != id {
		t.Fatalf("GetUserHotelBookingByID = (%+v, %v)", got, err)
	}
	if got, err := svc.GetHotelBookingByID(ctx, id); err != nil || got.ID != id {
		t.Fatalf("GetHotelBookingByID = (%+v, %v)", got, err)
	}
	if list, err := svc.GetHotelBookingsByHotelID(ctx, hotelID, 0, 10, nil); err != nil || len(list) != 1 {
		t.Fatalf("GetHotelBookingsByHotelID = (%+v, %v)", list, err)
	}
	if list, err := svc.GetHotelBookingsByRoomID(ctx, roomID, 0, 10, nil); err != nil || len(list) != 1 {
		t.Fatalf("GetHotelBookingsByRoomID = (%+v, %v)", list, err)
	}

	errRepo := &fakeBookingRepo{
		createErr:   boom,
		cancelErr:   boom,
		completeErr: boom,
		listErr:     boom,
		hbErr:       boom,
		hbsErr:      boom,
	}
	errSvc := NewBookingService(errRepo)

	if _, err := errSvc.CreateHotelBooking(ctx, domain.HotelBookingCreate{
		UserID:   userID,
		RoomID:   roomID,
		CheckIn:  checkIn,
		CheckOut: checkOut,
		Guests:   1,
	}); !errors.Is(err, boom) {
		t.Errorf("CreateHotelBooking err = %v", err)
	}
	if err := errSvc.CancelHotelBooking(ctx, id, userID); !errors.Is(err, boom) {
		t.Errorf("CancelHotelBooking err = %v", err)
	}
	if err := errSvc.CompleteHotelBooking(ctx, id); !errors.Is(err, boom) {
		t.Errorf("CompleteHotelBooking err = %v", err)
	}
	if _, err := errSvc.GetUserBookings(ctx, userID, 0, 10, domain.BookingFilter{}); !errors.Is(err, boom) {
		t.Errorf("GetUserBookings err = %v", err)
	}
	if _, err := errSvc.GetBookings(ctx, 0, 10, domain.BookingFilter{}); !errors.Is(err, boom) {
		t.Errorf("GetBookings err = %v", err)
	}
	if _, err := errSvc.GetUserHotelBookingByID(ctx, id, userID); !errors.Is(err, boom) {
		t.Errorf("GetUserHotelBookingByID err = %v", err)
	}
	if _, err := errSvc.GetHotelBookingByID(ctx, id); !errors.Is(err, boom) {
		t.Errorf("GetHotelBookingByID err = %v", err)
	}
	if _, err := errSvc.GetHotelBookingsByHotelID(ctx, hotelID, 0, 10, nil); !errors.Is(err, boom) {
		t.Errorf("GetHotelBookingsByHotelID err = %v", err)
	}
	if _, err := errSvc.GetHotelBookingsByRoomID(ctx, roomID, 0, 10, nil); !errors.Is(err, boom) {
		t.Errorf("GetHotelBookingsByRoomID err = %v", err)
	}
}
