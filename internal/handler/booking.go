package handler

import (
	"context"
	"net/http"
	"strings"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
)

type BookingService interface {
	CreateHotelBooking(
		context.Context,
		domain.HotelBookingCreate,
	) (uuid.UUID, error)
	CancelHotelBooking(context.Context, uuid.UUID, uuid.UUID) error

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

type hotelBookingCreateRequest struct {
	RoomID   string `json:"room_id"`
	CheckIn  string `json:"check_in"`
	CheckOut string `json:"check_out"`
	Guests   int16  `json:"guests"`
}

func MountBookings(
	r chi.Router,
	s BookingService,
	accessSecret string,
) {
	r.Route("/bookings", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(router.Auth(accessSecret))
			r.Use(router.RequireRole(domain.RoleUser))

			r.Get("/me", listUserBookings(s))
			r.Get("/me/hotels/{id}", getUserHotelBookingByID(s))
			r.Post("/me/hotels/{id}/cancel", cancelHotelBooking(s))
			r.Post("/hotels", createHotelBooking(s))
		})

		r.Group(func(r chi.Router) {
			r.Use(router.Auth(accessSecret))
			r.Use(router.RequireRole(domain.RoleAdmin, domain.RoleManager))

			r.Get("/", listBookings(s))
			r.Get("/hotels", listHotelBookings(s))
			r.Get("/hotels/{id}", getHotelBookingByID(s))
		})
	})
}

func createHotelBooking(s BookingService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		var req hotelBookingCreateRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var fields []FieldError

		roomID, err := parseID(strings.TrimSpace(req.RoomID))
		if err != nil {
			fields = append(fields, *fieldInvalid("room_id", "invalid_uuid",
				"room_id должен быть UUID."))
		}

		checkIn, inErr := time.Parse(time.DateOnly, strings.TrimSpace(req.CheckIn))
		if inErr != nil {
			fields = append(fields, *fieldInvalid("check_in", "invalid_date",
				"check_in должен быть датой в формате ГГГГ-ММ-ДД."))
		}

		checkOut, outErr := time.Parse(time.DateOnly, strings.TrimSpace(req.CheckOut))
		if outErr != nil {
			fields = append(fields, *fieldInvalid("check_out", "invalid_date",
				"check_out должен быть датой в формате ГГГГ-ММ-ДД."))
		}

		if inErr == nil {
			now := time.Now().UTC()
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
			if checkIn.Before(today) {
				fields = append(fields, *fieldInvalid("check_in", "date_in_past",
					"Дата заезда не может быть в прошлом."))
			}
			if outErr == nil && !checkOut.After(checkIn) {
				fields = append(fields, *fieldInvalid("check_out", "invalid_range",
					"Дата выезда должна быть позже даты заезда."))
			}
		}

		if req.Guests <= 0 {
			fields = append(fields, *fieldInvalid("guests", "too_small",
				"Количество гостей должно быть больше нуля."))
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		id, err := s.CreateHotelBooking(ctx, domain.HotelBookingCreate{
			UserID:   userID,
			RoomID:   roomID,
			CheckIn:  checkIn,
			CheckOut: checkOut,
			Guests:   req.Guests,
		})
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, idResponse{ID: id})
	}
}

func cancelHotelBooking(s BookingService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		id, fe := parseURLUUID(r, "id", "id бронирования должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.CancelHotelBooking(ctx, id, userID); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func listUserBookings(s BookingService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		offset, limit, filter, fields := parseBookingListQuery(r)
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		bookings, err := s.GetUserBookings(ctx, userID, offset, limit, filter)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if bookings == nil {
			bookings = []domain.Booking{}
		}

		writeJSON(w, r, bookings)
	}
}

func listBookings(s BookingService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		offset, limit, filter, fields := parseBookingListQuery(r)
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		bookings, err := s.GetBookings(ctx, offset, limit, filter)
		if err != nil {
			writeError(w, r, err)
			return
		}

		if bookings == nil {
			bookings = []domain.Booking{}
		}

		writeJSON(w, r, bookings)
	}
}

func getUserHotelBookingByID(s BookingService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		userID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		id, fe := parseURLUUID(r, "id", "id бронирования должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		hb, err := s.GetUserHotelBookingByID(ctx, id, userID)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, hb)
	}
}

func getHotelBookingByID(s BookingService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, fe := parseURLUUID(r, "id", "id бронирования должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		hb, err := s.GetHotelBookingByID(ctx, id)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, hb)
	}
}

func listHotelBookings(s BookingService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		offset, limit, fields := parsePage(q)
		statuses, statusFields := parseBookingStatuses(q)
		fields = append(fields, statusFields...)

		rawHotelID := strings.TrimSpace(first(q, "hotel_id"))
		rawRoomID := strings.TrimSpace(first(q, "room_id"))

		switch {
		case rawHotelID != "" && rawRoomID != "":
			fields = append(fields, FieldError{
				"hotel_id", "conflicting_params",
				"Параметр hotel_id не сочетается с room_id.",
			})
		case rawHotelID == "" && rawRoomID == "":
			fields = append(fields, *fieldRequired("hotel_id",
				"Укажите hotel_id или room_id."))
		}

		var (
			targetID uuid.UUID
			byHotel  bool
		)

		if rawHotelID != "" && rawRoomID == "" {
			id, err := parseID(rawHotelID)
			if err != nil {
				fields = append(fields, *fieldInvalid("hotel_id", "invalid_uuid",
					"hotel_id должен быть UUID."))
			} else {
				targetID = id
				byHotel = true
			}
		}

		if rawRoomID != "" && rawHotelID == "" {
			id, err := parseID(rawRoomID)
			if err != nil {
				fields = append(fields, *fieldInvalid("room_id", "invalid_uuid",
					"room_id должен быть UUID."))
			} else {
				targetID = id
			}
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		var (
			bookings []domain.HotelBooking
			err      error
		)
		if byHotel {
			bookings, err = s.GetHotelBookingsByHotelID(ctx, targetID, offset, limit, statuses)
		} else {
			bookings, err = s.GetHotelBookingsByRoomID(ctx, targetID, offset, limit, statuses)
		}
		if err != nil {
			writeError(w, r, err)
			return
		}

		if bookings == nil {
			bookings = []domain.HotelBooking{}
		}

		writeJSON(w, r, bookings)
	}
}

func parseBookingListQuery(
	r *http.Request,
) (uint64, uint64, domain.BookingFilter, []FieldError) {
	q := r.URL.Query()

	offset, limit, fields := parsePage(q)

	kinds, kindFields := parseBookingKinds(q)
	fields = append(fields, kindFields...)

	statuses, statusFields := parseBookingStatuses(q)
	fields = append(fields, statusFields...)

	return offset, limit, domain.BookingFilter{
		Kinds:    kinds,
		Statuses: statuses,
	}, fields
}

func parseBookingKinds(
	q map[string][]string,
) ([]domain.BookingKind, []FieldError) {
	raw := q["kind"]
	if len(raw) == 0 {
		return nil, nil
	}

	kinds := make([]domain.BookingKind, 0, len(raw))
	for _, s := range raw {
		switch k := domain.BookingKind(strings.TrimSpace(s)); k {
		case domain.BookingHotel:
			kinds = append(kinds, k)
		default:
			return nil, []FieldError{*fieldInvalid("kind", "invalid_value",
				"Допустимые типы бронирования: hotel.")}
		}
	}

	return kinds, nil
}

func parseBookingStatuses(
	q map[string][]string,
) ([]domain.BookingStatus, []FieldError) {
	raw := q["status"]
	if len(raw) == 0 {
		return nil, nil
	}

	statuses := make([]domain.BookingStatus, 0, len(raw))
	for _, s := range raw {
		switch st := domain.BookingStatus(strings.TrimSpace(s)); st {
		case domain.BookingConfirmed, domain.BookingCancelled, domain.BookingCompleted:
			statuses = append(statuses, st)
		default:
			return nil, []FieldError{*fieldInvalid("status", "invalid_value",
				"Допустимые статусы бронирования: confirmed, cancelled, completed.")}
		}
	}

	return statuses, nil
}
