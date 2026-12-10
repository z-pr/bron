package service

import (
	"context"
	"strings"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/pkg/validate"
	"github.com/z-pr/bron/pkg/xtime"
)

type BookingRepository interface {
	CreateHotelBooking(
		context.Context,
		domain.HotelBookingCreate,
	) (uuid.UUID, error)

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
	var fields []validate.FieldError

	today := xtime.TodayUTC()
	if c.CheckIn.Before(today) {
		fields = append(fields, validate.FieldError{Field: "check_in", Code: validate.CodeDateInPast})
	}
	if !c.CheckOut.After(c.CheckIn) {
		fields = append(fields, validate.FieldError{Field: "check_out", Code: validate.CodeInvalidRange})
	}
	if c.Guests <= 0 {
		fields = append(fields, validate.FieldError{Field: "guests", Code: validate.CodeTooSmall})
	}

	if len(fields) > 0 {
		return uuid.Nil(), validate.Fields(fields...)
	}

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
	offset, limit, f, err := normalizeBookingQuery(offset, limit, f)
	if err != nil {
		return nil, err
	}

	return s.r.GetUserBookings(ctx, userID, offset, limit, f)
}

func (s *BookingService) GetBookings(
	ctx context.Context,
	offset, limit uint64,
	f domain.BookingFilter,
) ([]domain.Booking, error) {
	offset, limit, f, err := normalizeBookingQuery(offset, limit, f)
	if err != nil {
		return nil, err
	}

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
	offset, limit, statuses, err := normalizeHotelBookingQuery(offset, limit, statuses)
	if err != nil {
		return nil, err
	}

	return s.r.GetHotelBookingsByHotelID(ctx, hotelID, offset, limit, statuses)
}

func (s *BookingService) GetHotelBookingsByRoomID(
	ctx context.Context,
	roomID uuid.UUID,
	offset, limit uint64,
	statuses []domain.BookingStatus,
) ([]domain.HotelBooking, error) {
	offset, limit, statuses, err := normalizeHotelBookingQuery(offset, limit, statuses)
	if err != nil {
		return nil, err
	}

	return s.r.GetHotelBookingsByRoomID(ctx, roomID, offset, limit, statuses)
}

func normalizeBookingQuery(
	offset, limit uint64,
	f domain.BookingFilter,
) (uint64, uint64, domain.BookingFilter, error) {
	var fields []validate.FieldError

	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if len(f.Kinds) > 0 {
		normalized := make([]domain.BookingKind, 0, len(f.Kinds))
		for _, raw := range f.Kinds {
			k := domain.BookingKind(strings.TrimSpace(string(raw)))
			if k == domain.BookingHotel {
				normalized = append(normalized, k)
			} else {
				fields = append(fields, validate.FieldError{Field: "kind", Code: validate.CodeInvalidValue})
				normalized = nil
				break
			}
		}
		f.Kinds = normalized
	}

	statuses, statusFields := validateBookingStatuses(f.Statuses)
	fields = append(fields, statusFields...)
	f.Statuses = statuses

	if len(fields) > 0 {
		return 0, 0, domain.BookingFilter{}, validate.Fields(fields...)
	}

	return offset, limit, f, nil
}

func normalizeHotelBookingQuery(
	offset, limit uint64,
	statuses []domain.BookingStatus,
) (uint64, uint64, []domain.BookingStatus, error) {
	var fields []validate.FieldError

	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		fields = append(fields, *fe)
	}

	normalized, statusFields := validateBookingStatuses(statuses)
	fields = append(fields, statusFields...)

	if len(fields) > 0 {
		return 0, 0, nil, validate.Fields(fields...)
	}

	return offset, limit, normalized, nil
}

func validateBookingStatuses(
	raw []domain.BookingStatus,
) ([]domain.BookingStatus, []validate.FieldError) {
	if len(raw) == 0 {
		return nil, nil
	}

	normalized := make([]domain.BookingStatus, 0, len(raw))
	for _, item := range raw {
		st := domain.BookingStatus(strings.TrimSpace(string(item)))
		switch st {
		case domain.BookingConfirmed, domain.BookingCancelled, domain.BookingCompleted:
			normalized = append(normalized, st)
		default:
			return nil, []validate.FieldError{{Field: "status", Code: validate.CodeInvalidValue}}
		}
	}

	return normalized, nil
}
