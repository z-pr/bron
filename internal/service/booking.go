package service

import (
	"context"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type BookingRepository interface {
	CreateHotelBooking(context.Context, domain.HotelBookingCreate) (uuid.UUID, error)
	CancelHotelBooking(context.Context, uuid.UUID, uuid.UUID) error
	CompleteHotelBooking(context.Context, uuid.UUID) error

	GetUserBookings(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
		domain.BookingFilter,
	) ([]domain.Booking, error)
	GetBookings(
		context.Context,
		uint64,
		uint64,
		domain.BookingFilter,
	) ([]domain.Booking, error)

	GetUserHotelBookingByID(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (domain.HotelBooking, error)
	GetHotelBookingByID(context.Context, uuid.UUID) (domain.HotelBooking, error)

	GetHotelBookingsByHotelID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
		[]domain.BookingStatus,
	) ([]domain.HotelBooking, error)
	GetHotelBookingsByRoomID(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
		[]domain.BookingStatus,
	) ([]domain.HotelBooking, error)
}

type BookingService struct {
	r BookingRepository
}

func NewBookingService(r BookingRepository) BookingService {
	return BookingService{r}
}

func (s *BookingService) CreateHotelBooking(
	ctx context.Context,
	c domain.HotelBookingCreate,
) (uuid.UUID, error) {
	return s.r.CreateHotelBooking(ctx, c)
}

func (s *BookingService) CancelHotelBooking(
	ctx context.Context,
	bookingID, userID uuid.UUID,
) error {
	return s.r.CancelHotelBooking(ctx, bookingID, userID)
}

func (s *BookingService) CompleteHotelBooking(
	ctx context.Context,
	bookingID uuid.UUID,
) error {
	return s.r.CompleteHotelBooking(ctx, bookingID)
}

func (s *BookingService) GetUserBookings(
	ctx context.Context,
	userID uuid.UUID,
	offset, limit uint64,
	f domain.BookingFilter,
) ([]domain.Booking, error) {
	return s.r.GetUserBookings(ctx, userID, offset, limit, f)
}

func (s *BookingService) GetBookings(
	ctx context.Context,
	offset, limit uint64,
	f domain.BookingFilter,
) ([]domain.Booking, error) {
	return s.r.GetBookings(ctx, offset, limit, f)
}

func (s *BookingService) GetUserHotelBookingByID(
	ctx context.Context,
	bookingID, userID uuid.UUID,
) (domain.HotelBooking, error) {
	return s.r.GetUserHotelBookingByID(ctx, bookingID, userID)
}

func (s *BookingService) GetHotelBookingByID(
	ctx context.Context,
	bookingID uuid.UUID,
) (domain.HotelBooking, error) {
	return s.r.GetHotelBookingByID(ctx, bookingID)
}

func (s *BookingService) GetHotelBookingsByHotelID(
	ctx context.Context,
	hotelID uuid.UUID,
	offset, limit uint64,
	statuses []domain.BookingStatus,
) ([]domain.HotelBooking, error) {
	return s.r.GetHotelBookingsByHotelID(ctx, hotelID, offset, limit, statuses)
}

func (s *BookingService) GetHotelBookingsByRoomID(
	ctx context.Context,
	roomID uuid.UUID,
	offset, limit uint64,
	statuses []domain.BookingStatus,
) ([]domain.HotelBooking, error) {
	return s.r.GetHotelBookingsByRoomID(ctx, roomID, offset, limit, statuses)
}
