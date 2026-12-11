package handler

import (
	"context"
	"net/http"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
)

type HotelService interface {
	CreateHotel(
		context.Context,
		uuid.UUID,
		domain.HotelCreate,
	) (uuid.UUID, error)

	UpdateHotel(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		domain.HotelUpdate,
	) error

	GetHotelByID(context.Context, uuid.UUID, bool) (domain.Hotel, error)

	GetHotels(
		context.Context,
		uint64,
		uint64,
		domain.HotelFilter,
		bool,
	) ([]domain.Hotel, error)

	SetHotelStatus(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		domain.HotelStatus,
	) error

	CreateHotelContact(
		context.Context,
		uuid.UUID,
		domain.HotelContactCreate,
	) (uuid.UUID, error)

	GetHotelContacts(
		context.Context,
		uuid.UUID,
		bool,
	) ([]domain.HotelContact, error)

	DeleteHotelContact(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		uuid.UUID,
	) error

	CreateRoomClass(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		string,
	) (uuid.UUID, error)

	GetRoomClasses(
		context.Context,
		uuid.UUID,
		bool,
	) ([]domain.HotelRoomClass, error)

	DeleteRoomClass(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		uuid.UUID,
	) error
}

type idResponse struct {
	ID uuid.UUID `json:"id"`
}

type hotelCreateRequest struct {
	Name    string `json:"name"    validate:"text=120"`
	Country string `json:"country" validate:"text=100"`
	City    string `json:"city"    validate:"text=100"`
	Address string `json:"address" validate:"text=250"`
}

type hotelStatusRequest struct {
	Status domain.HotelStatus `json:"status" validate:"oneof=active|unavailable|archived"`
}

type hotelContactCreateRequest struct {
	Kind  domain.HotelContactKind `json:"kind"`
	Value string                  `json:"value"`
}

type roomClassCreateRequest struct {
	Name string `json:"name" validate:"text=50"`
}

func MountHotels(
	r chi.Router,
	hotels HotelService,
	rooms HotelRoomService,
	accessSecret string,
	revoker router.RevocationChecker,
) {
	r.Route("/hotels", func(r chi.Router) {
		RegisterHotelHandler(hotels, r, accessSecret, revoker)
		RegisterHotelRoomHandler(rooms, r, accessSecret, revoker)
	})
}

func RegisterHotelHandler(
	s HotelService,
	r chi.Router,
	accessSecret string,
	revoker router.RevocationChecker,
) {
	r.Group(func(r chi.Router) {
		r.Use(router.OptionalAuth(accessSecret, revoker))

		r.Get("/", listHotels(s))
		r.Get("/{hotel_id}", getHotelByID(s))
		r.Get("/{hotel_id}/contacts", listHotelContacts(s))
		r.Get("/{hotel_id}/room-classes", listRoomClasses(s))
	})

	r.Group(func(r chi.Router) {
		r.Use(router.Auth(accessSecret, revoker))
		r.Use(router.RequireRole(domain.RoleAdmin, domain.RoleManager))

		r.Post("/", createHotel(s))
		r.Put("/{hotel_id}", updateHotel(s))
		r.Patch("/{hotel_id}/status", setHotelStatus(s))

		r.Post("/{hotel_id}/contacts", createHotelContact(s))
		r.Delete("/{hotel_id}/contacts/{id}", deleteHotelContact(s))

		r.Post("/{hotel_id}/room-classes", createRoomClass(s))
		r.Delete("/{hotel_id}/room-classes/{id}", deleteRoomClass(s))
	})
}

func isStaff(r *http.Request) bool {
	claims, ok := router.ClaimsFromContext(r.Context())
	if !ok || claims == nil {
		return false
	}

	return claims.Role == domain.RoleAdmin || claims.Role == domain.RoleManager
}

func createHotel(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		var req hotelCreateRequest
		if !decodeAndValidate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		id, err := s.CreateHotel(ctx, actorID, domain.HotelCreate{
			Name:    req.Name,
			Country: req.Country,
			City:    req.City,
			Address: req.Address,
		})
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, idResponse{ID: id})
	}
}

func updateHotel(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		var req domain.HotelUpdate
		if !decodeAndValidateUpdate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.UpdateHotel(ctx, actorID, hotelID, req); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func getHotelByID(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		h, err := s.GetHotelByID(ctx, hotelID, isStaff(r))
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, h)
	}
}

func listHotels(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()

		offset, limit, fields := parsePage(q)
		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		rawStatuses := q["status"]
		statuses := make([]domain.HotelStatus, 0, len(rawStatuses))
		for _, st := range rawStatuses {
			statuses = append(statuses, domain.HotelStatus(st))
		}

		var country domain.Null[string]
		if raw := first(q, "country"); raw != "" {
			country = domain.Some(raw)
		}

		var city domain.Null[string]
		if raw := first(q, "city"); raw != "" {
			city = domain.Some(raw)
		}

		ctx, cancel := callContext(r)
		defer cancel()

		hotels, err := s.GetHotels(ctx, offset, limit, domain.HotelFilter{
			Country:  country,
			City:     city,
			Statuses: statuses,
		}, isStaff(r))
		if err != nil {
			writeError(w, r, err)
			return
		}

		if hotels == nil {
			hotels = []domain.Hotel{}
		}

		writeJSON(w, r, hotels)
	}
}

func setHotelStatus(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		var req hotelStatusRequest
		if !decodeAndValidate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.SetHotelStatus(
			ctx,
			actorID,
			hotelID,
			req.Status,
		); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func createHotelContact(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		var req hotelContactCreateRequest
		if !decodeBody(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		id, err := s.CreateHotelContact(ctx, actorID, domain.HotelContactCreate{
			HotelID: hotelID,
			Kind:    req.Kind,
			Value:   req.Value,
		})
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, idResponse{ID: id})
	}
}

func listHotelContacts(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		contacts, err := s.GetHotelContacts(ctx, hotelID, isStaff(r))
		if err != nil {
			writeError(w, r, err)
			return
		}

		if contacts == nil {
			contacts = []domain.HotelContact{}
		}

		writeJSON(w, r, contacts)
	}
}

func deleteHotelContact(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		var fields []FieldError

		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			fields = append(fields, *fe)
		}

		id, fe := parseURLUUID(r, "id", "id контакта должен быть UUID")
		if fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.DeleteHotelContact(ctx, actorID, id, hotelID); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func createRoomClass(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		var req roomClassCreateRequest
		if !decodeAndValidate(w, r, &req) {
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		id, err := s.CreateRoomClass(ctx, actorID, hotelID, req.Name)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, idResponse{ID: id})
	}
}

func listRoomClasses(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		classes, err := s.GetRoomClasses(ctx, hotelID, isStaff(r))
		if err != nil {
			writeError(w, r, err)
			return
		}

		if classes == nil {
			classes = []domain.HotelRoomClass{}
		}

		writeJSON(w, r, classes)
	}
}

func deleteRoomClass(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, errInternal)
			return
		}

		var fields []FieldError

		hotelID, fe := parseURLUUID(r, "hotel_id", msgHotelIDUUID)
		if fe != nil {
			fields = append(fields, *fe)
		}

		id, fe := parseURLUUID(r, "id", "id класса номера должен быть UUID")
		if fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()

		if err := s.DeleteRoomClass(ctx, actorID, id, hotelID); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}
