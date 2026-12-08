package handler

import (
	"context"
	"net/http"
	"strings"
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

	GetHotelByID(context.Context, uuid.UUID) (domain.Hotel, error)
	GetHotelByIDForStaff(context.Context, uuid.UUID) (domain.Hotel, error)

	GetHotels(
		context.Context,
		uint64,
		uint64,
		domain.HotelFilter,
	) ([]domain.Hotel, error)

	GetHotelsForStaff(
		context.Context,
		uint64,
		uint64,
		domain.HotelFilter,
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

	GetHotelContacts(context.Context, uuid.UUID) ([]domain.HotelContact, error)

	GetHotelContactsForStaff(
		context.Context,
		uuid.UUID,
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

	GetRoomClasses(context.Context, uuid.UUID) ([]domain.HotelRoomClass, error)

	GetRoomClassesForStaff(
		context.Context,
		uuid.UUID,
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
	Name    string `json:"name"`
	Country string `json:"country"`
	City    string `json:"city"`
	Address string `json:"address"`
}

type hotelStatusRequest struct {
	Status domain.HotelStatus `json:"status"`
}

type hotelContactCreateRequest struct {
	Kind  domain.HotelContactKind `json:"kind"`
	Value string                  `json:"value"`
}

type roomClassCreateRequest struct {
	Name string `json:"name"`
}

func MountHotels(
	r chi.Router,
	hotels HotelService,
	rooms HotelRoomService,
	accessSecret string,
) {
	r.Route("/hotels", func(r chi.Router) {
		RegisterHotelHandler(hotels, r, accessSecret)
		RegisterHotelRoomHandler(rooms, r, accessSecret)
	})
}

func RegisterHotelHandler(
	s HotelService,
	r chi.Router,
	accessSecret string,
) {
	r.Group(func(r chi.Router) {
		r.Use(router.OptionalAuth(accessSecret))

		r.Get("/", listHotels(s))
		r.Get("/{hotel_id}", getHotelByID(s))
		r.Get("/{hotel_id}/contacts", listHotelContacts(s))
		r.Get("/{hotel_id}/room-classes", listRoomClasses(s))
	})

	r.Group(func(r chi.Router) {
		r.Use(router.Auth(accessSecret))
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

func validTextField(
	field, raw string,
	maxLen int,
	reqMsg, longMsg string,
) (string, *FieldError) {
	v := strings.Join(strings.Fields(raw), " ")

	switch {
	case v == "":
		return "", fieldRequired(field, reqMsg)
	case len([]rune(v)) > maxLen:
		return "", fieldInvalid(field, "too_long", longMsg)
	}

	return v, nil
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
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		var req hotelCreateRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var fields []FieldError

		name, fe := validTextField(
			"name", req.Name, 120,
			"Укажите название отеля.",
			"Название отеля не должно превышать 120 символов.",
		)
		if fe != nil {
			fields = append(fields, *fe)
		}

		country, fe := validTextField(
			"country", req.Country, 100,
			"Укажите страну.",
			"Название страны не должно превышать 100 символов.",
		)
		if fe != nil {
			fields = append(fields, *fe)
		}

		city, fe := validTextField(
			"city", req.City, 100,
			"Укажите город.",
			"Название города не должно превышать 100 символов.",
		)
		if fe != nil {
			fields = append(fields, *fe)
		}

		address, fe := validTextField(
			"address", req.Address, 250,
			"Укажите адрес.",
			"Адрес не должен превышать 250 символов.",
		)
		if fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		id, err := s.CreateHotel(ctx, actorID, domain.HotelCreate{
			Name:    name,
			Country: country,
			City:    city,
			Address: address,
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
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		var req domain.HotelUpdate
		if !decodeBody(w, r, &req) {
			return
		}

		if !req.Name.Valid && !req.Country.Valid && !req.City.Valid &&
			!req.Address.Valid {
			writeError(w, r, invalidFields(FieldError{
				"body", "empty_update",
				"Укажите хотя бы одно поле: name, country, city или address.",
			}))
			return
		}

		var fields []FieldError

		if req.Name.Valid {
			v, fe := validTextField(
				"name", req.Name.Val, 120,
				"Укажите название отеля.",
				"Название отеля не должно превышать 120 символов.",
			)
			if fe != nil {
				fields = append(fields, *fe)
			} else {
				req.Name = domain.Some(v)
			}
		}

		if req.Country.Valid {
			v, fe := validTextField(
				"country", req.Country.Val, 100,
				"Укажите страну.",
				"Название страны не должно превышать 100 символов.",
			)
			if fe != nil {
				fields = append(fields, *fe)
			} else {
				req.Country = domain.Some(v)
			}
		}

		if req.City.Valid {
			v, fe := validTextField(
				"city", req.City.Val, 100,
				"Укажите город.",
				"Название города не должно превышать 100 символов.",
			)
			if fe != nil {
				fields = append(fields, *fe)
			} else {
				req.City = domain.Some(v)
			}
		}

		if req.Address.Valid {
			v, fe := validTextField(
				"address", req.Address.Val, 250,
				"Укажите адрес.",
				"Адрес не должен превышать 250 символов.",
			)
			if fe != nil {
				fields = append(fields, *fe)
			} else {
				req.Address = domain.Some(v)
			}
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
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
		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		var (
			h   domain.Hotel
			err error
		)
		if isStaff(r) {
			h, err = s.GetHotelByIDForStaff(ctx, hotelID)
		} else {
			h, err = s.GetHotelByID(ctx, hotelID)
		}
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

		statuses, statusFields := parseHotelStatuses(q)
		fields = append(fields, statusFields...)

		var country domain.Null[string]
		if raw := strings.TrimSpace(first(q, "country")); raw != "" {
			country = domain.Some(raw)
		}

		var city domain.Null[string]
		if raw := strings.TrimSpace(first(q, "city")); raw != "" {
			city = domain.Some(raw)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		filter := domain.HotelFilter{
			Country:  country,
			City:     city,
			Statuses: statuses,
		}
		var (
			hotels []domain.Hotel
			err    error
		)
		if isStaff(r) {
			hotels, err = s.GetHotelsForStaff(ctx, offset, limit, filter)
		} else {
			hotels, err = s.GetHotels(ctx, offset, limit, filter)
		}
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

func parseHotelStatuses(
	q map[string][]string,
) ([]domain.HotelStatus, []FieldError) {
	raw := q["status"]
	if len(raw) == 0 {
		return nil, nil
	}

	statuses := make([]domain.HotelStatus, 0, len(raw))
	for _, s := range raw {
		switch st := domain.HotelStatus(strings.TrimSpace(s)); st {
		case domain.HotelActive, domain.HotelUnavailable, domain.HotelArchived:
			statuses = append(statuses, st)
		default:
			return nil, []FieldError{*fieldInvalid("status", "invalid_value",
				"Допустимые статусы отеля: active, unavailable, archived.")}
		}
	}

	return statuses, nil
}

func setHotelStatus(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		var req hotelStatusRequest
		if !decodeBody(w, r, &req) {
			return
		}

		switch req.Status {
		case domain.HotelActive, domain.HotelUnavailable, domain.HotelArchived:
		default:
			writeError(
				w,
				r,
				invalidFields(*fieldInvalid("status", "invalid_value",
					"Допустимые статусы отеля: active, unavailable, archived.")),
			)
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
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		var req hotelContactCreateRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var value string

		switch req.Kind {
		case domain.HotelContactPhone:
			v, fe := validPhone("value", req.Value)
			if fe != nil {
				writeError(w, r, invalidFields(*fe))
				return
			}
			value = v
		case domain.HotelContactEmail:
			v, fe := validEmail("value", req.Value)
			if fe != nil {
				writeError(w, r, invalidFields(*fe))
				return
			}
			value = v
		case domain.HotelContactWebURL:
			v, fe := validTextField(
				"value", req.Value, 254,
				"Укажите ссылку.",
				"Ссылка не должна превышать 254 символа.",
			)
			if fe != nil {
				writeError(w, r, invalidFields(*fe))
				return
			}
			if !strings.HasPrefix(v, "http://") &&
				!strings.HasPrefix(v, "https://") {
				writeError(
					w,
					r,
					invalidFields(*fieldInvalid("value", "invalid_format",
						"Ссылка должна начинаться с http:// или https://.")),
				)
				return
			}
			value = v
		default:
			writeError(
				w,
				r,
				invalidFields(*fieldInvalid("kind", "invalid_value",
					"Допустимые типы контакта: phone, email, weburl.")),
			)
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		id, err := s.CreateHotelContact(ctx, actorID, domain.HotelContactCreate{
			HotelID: hotelID,
			Kind:    req.Kind,
			Value:   value,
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
		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		var (
			contacts []domain.HotelContact
			err      error
		)
		if isStaff(r) {
			contacts, err = s.GetHotelContactsForStaff(ctx, hotelID)
		} else {
			contacts, err = s.GetHotelContacts(ctx, hotelID)
		}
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
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		var fields []FieldError

		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			fields = append(fields, *fe)
		}

		id, fe := parseURLUUID(r, "id", "id контакта должен быть UUID.")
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
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		var req roomClassCreateRequest
		if !decodeBody(w, r, &req) {
			return
		}

		name, fe := validTextField(
			"name", req.Name, 50,
			"Укажите название класса номера.",
			"Название класса номера не должно превышать 50 символов.",
		)
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		id, err := s.CreateRoomClass(ctx, actorID, hotelID, name)
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, idResponse{ID: id})
	}
}

func listRoomClasses(s HotelService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		var (
			classes []domain.HotelRoomClass
			err     error
		)
		if isStaff(r) {
			classes, err = s.GetRoomClassesForStaff(ctx, hotelID)
		} else {
			classes, err = s.GetRoomClasses(ctx, hotelID)
		}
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
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		var fields []FieldError

		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			fields = append(fields, *fe)
		}

		id, fe := parseURLUUID(r, "id", "id класса номера должен быть UUID.")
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
