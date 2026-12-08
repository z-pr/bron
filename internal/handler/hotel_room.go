package handler

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/router"
)

type HotelRoomService interface {
	CreateRoom(
		context.Context,
		uuid.UUID,
		domain.HotelRoomCreate,
	) (uuid.UUID, error)
	UpdateRoom(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		uuid.UUID,
		domain.HotelRoomUpdate,
	) error
	GetRoomByID(context.Context, uuid.UUID, uuid.UUID) (domain.HotelRoom, error)
	GetRoomByIDForStaff(
		context.Context,
		uuid.UUID,
		uuid.UUID,
	) (domain.HotelRoom, error)
	GetHotelRooms(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
		domain.HotelRoomFilter,
	) ([]domain.HotelRoom, error)
	GetHotelRoomsForStaff(
		context.Context,
		uuid.UUID,
		uint64,
		uint64,
		domain.HotelRoomFilter,
	) ([]domain.HotelRoom, error)
	SetRoomStatus(
		context.Context,
		uuid.UUID,
		uuid.UUID,
		uuid.UUID,
		domain.RoomStatus,
	) error
}

type hotelRoomCreateRequest struct {
	ClassID    string  `json:"class_id"`
	Name       string  `json:"name"`
	MaxPersons int16   `json:"max_persons"`
	NightPrice float64 `json:"night_price"`
}

type hotelRoomUpdateRequest struct {
	ClassID    domain.Null[string]  `json:"class_id"`
	Name       domain.Null[string]  `json:"name"`
	MaxPersons domain.Null[int16]   `json:"max_persons"`
	NightPrice domain.Null[float64] `json:"night_price"`
}

type roomStatusRequest struct {
	Status domain.RoomStatus `json:"status"`
}

func RegisterHotelRoomHandler(
	s HotelRoomService,
	r chi.Router,
	accessSecret string,
) {
	r.Route("/{hotel_id}/rooms", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(router.OptionalAuth(accessSecret))

			r.Get("/", listHotelRooms(s))
			r.Get("/{room_id}", getRoomByID(s))
		})

		r.Group(func(r chi.Router) {
			r.Use(router.Auth(accessSecret))
			r.Use(router.RequireRole(domain.RoleAdmin, domain.RoleManager))

			r.Post("/", createRoom(s))
			r.Put("/{room_id}", updateRoom(s))
			r.Patch("/{room_id}/status", setRoomStatus(s))
		})
	})
}

func createRoom(s HotelRoomService) http.HandlerFunc {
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

		var req hotelRoomCreateRequest
		if !decodeBody(w, r, &req) {
			return
		}

		var fields []FieldError

		classID, err := parseID(req.ClassID)
		if err != nil {
			fields = append(fields, *fieldInvalid("class_id", "invalid_uuid",
				"class_id должен быть UUID."))
		}

		name, fe := validTextField(
			"name", req.Name, 50,
			"Укажите название номера.",
			"Название номера не должно превышать 50 символов.",
		)
		if fe != nil {
			fields = append(fields, *fe)
		}

		if req.MaxPersons <= 0 {
			fields = append(fields, *fieldInvalid("max_persons", "too_small",
				"Количество мест должно быть больше нуля."))
		}

		if req.NightPrice <= 0 {
			fields = append(fields, *fieldInvalid("night_price", "too_small",
				"Цена за ночь должна быть больше нуля."))
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		id, err := s.CreateRoom(ctx, actorID, domain.HotelRoomCreate{
			HotelID:    hotelID,
			ClassID:    classID,
			Name:       name,
			MaxPersons: req.MaxPersons,
			NightPrice: req.NightPrice,
		})
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, idResponse{ID: id})
	}
}

func updateRoom(s HotelRoomService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actorID, ok := claimsOf(r)
		if !ok {
			writeError(w, r, newError(Internal, "internal", internalMessage))
			return
		}

		var pathFields []FieldError

		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			pathFields = append(pathFields, *fe)
		}

		roomID, fe := parseURLUUID(r, "room_id", "room_id должен быть UUID.")
		if fe != nil {
			pathFields = append(pathFields, *fe)
		}

		if len(pathFields) > 0 {
			writeError(w, r, invalidFields(pathFields...))
			return
		}

		var req hotelRoomUpdateRequest
		if !decodeBody(w, r, &req) {
			return
		}

		if !req.ClassID.Valid && !req.Name.Valid &&
			!req.MaxPersons.Valid && !req.NightPrice.Valid {
			writeError(w, r, invalidFields(FieldError{
				"body", "empty_update",
				"Укажите хотя бы одно поле: class_id, name, max_persons или night_price.",
			}))
			return
		}

		var (
			fields []FieldError
			upd    domain.HotelRoomUpdate
		)

		if req.ClassID.Valid {
			cid, err := parseID(req.ClassID.Val)
			if err != nil {
				fields = append(fields, *fieldInvalid("class_id", "invalid_uuid",
					"class_id должен быть UUID."))
			} else {
				upd.ClassID = domain.Some(cid)
			}
		}

		if req.Name.Valid {
			v, fe := validTextField(
				"name", req.Name.Val, 50,
				"Укажите название номера.",
				"Название номера не должно превышать 50 символов.",
			)
			if fe != nil {
				fields = append(fields, *fe)
			} else {
				upd.Name = domain.Some(v)
			}
		}

		if req.MaxPersons.Valid {
			if req.MaxPersons.Val <= 0 {
				fields = append(fields, *fieldInvalid("max_persons", "too_small",
					"Количество мест должно быть больше нуля."))
			} else {
				upd.MaxPersons = req.MaxPersons
			}
		}

		if req.NightPrice.Valid {
			if req.NightPrice.Val <= 0 {
				fields = append(fields, *fieldInvalid("night_price", "too_small",
					"Цена за ночь должна быть больше нуля."))
			} else {
				upd.NightPrice = req.NightPrice
			}
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.UpdateRoom(ctx, actorID, roomID, hotelID, upd); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}

func getRoomByID(s HotelRoomService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var fields []FieldError

		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			fields = append(fields, *fe)
		}

		roomID, fe := parseURLUUID(r, "room_id", "room_id должен быть UUID.")
		if fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		var (
			rm  domain.HotelRoom
			err error
		)
		if isStaff(r) {
			rm, err = s.GetRoomByIDForStaff(ctx, roomID, hotelID)
		} else {
			rm, err = s.GetRoomByID(ctx, roomID, hotelID)
		}
		if err != nil {
			writeError(w, r, err)
			return
		}

		writeJSON(w, r, rm)
	}
}

func listHotelRooms(s HotelRoomService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hotelID, fe := parseURLUUID(r, "hotel_id", "hotel_id должен быть UUID.")
		if fe != nil {
			writeError(w, r, invalidFields(*fe))
			return
		}

		q := r.URL.Query()

		offset, limit, fields := parsePage(q)

		statuses, statusFields := parseRoomStatuses(q)
		fields = append(fields, statusFields...)

		var classID domain.Null[uuid.UUID]
		if raw := strings.TrimSpace(first(q, "class_id")); raw != "" {
			cid, err := parseID(raw)
			if err != nil {
				fields = append(fields, *fieldInvalid("class_id", "invalid_uuid",
					"class_id должен быть UUID."))
			} else {
				classID = domain.Some(cid)
			}
		}

		var minPersons domain.Null[int16]
		if raw := strings.TrimSpace(first(q, "min_persons")); raw != "" {
			n, err := strconv.ParseInt(raw, 10, 16)
			if err != nil || n <= 0 {
				fields = append(fields, *fieldInvalid("min_persons", "invalid_number",
					"min_persons должен быть целым числом больше нуля."))
			} else {
				minPersons = domain.Some(int16(n))
			}
		}

		var minPrice domain.Null[float64]
		if raw := strings.TrimSpace(first(q, "min_price")); raw != "" {
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || v <= 0 {
				fields = append(fields, *fieldInvalid("min_price", "invalid_number",
					"min_price должен быть числом больше нуля."))
			} else {
				minPrice = domain.Some(v)
			}
		}

		var maxPrice domain.Null[float64]
		if raw := strings.TrimSpace(first(q, "max_price")); raw != "" {
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || v <= 0 {
				fields = append(fields, *fieldInvalid("max_price", "invalid_number",
					"max_price должен быть числом больше нуля."))
			} else {
				maxPrice = domain.Some(v)
			}
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		filter := domain.HotelRoomFilter{
			ClassID:    classID,
			MinPersons: minPersons,
			MinPrice:   minPrice,
			MaxPrice:   maxPrice,
			Statuses:   statuses,
		}
		var (
			rooms []domain.HotelRoom
			err   error
		)
		if isStaff(r) {
			rooms, err = s.GetHotelRoomsForStaff(ctx, hotelID, offset, limit, filter)
		} else {
			rooms, err = s.GetHotelRooms(ctx, hotelID, offset, limit, filter)
		}
		if err != nil {
			writeError(w, r, err)
			return
		}

		if rooms == nil {
			rooms = []domain.HotelRoom{}
		}

		writeJSON(w, r, rooms)
	}
}

func parseRoomStatuses(
	q map[string][]string,
) ([]domain.RoomStatus, []FieldError) {
	raw := q["status"]
	if len(raw) == 0 {
		return nil, nil
	}

	statuses := make([]domain.RoomStatus, 0, len(raw))
	for _, s := range raw {
		switch st := domain.RoomStatus(strings.TrimSpace(s)); st {
		case domain.RoomActive, domain.RoomUnavailable, domain.RoomArchived:
			statuses = append(statuses, st)
		default:
			return nil, []FieldError{*fieldInvalid("status", "invalid_value",
				"Допустимые статусы номера: active, unavailable, archived.")}
		}
	}

	return statuses, nil
}

func setRoomStatus(s HotelRoomService) http.HandlerFunc {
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

		roomID, fe := parseURLUUID(r, "room_id", "room_id должен быть UUID.")
		if fe != nil {
			fields = append(fields, *fe)
		}

		if len(fields) > 0 {
			writeError(w, r, invalidFields(fields...))
			return
		}

		var req roomStatusRequest
		if !decodeBody(w, r, &req) {
			return
		}

		switch req.Status {
		case domain.RoomActive, domain.RoomUnavailable, domain.RoomArchived:
		default:
			writeError(w, r, invalidFields(*fieldInvalid("status", "invalid_value",
				"Допустимые статусы номера: active, unavailable, archived.")))
			return
		}

		ctx, cancel := callContext(r)
		defer cancel()
		if err := s.SetRoomStatus(ctx, actorID, roomID, hotelID, req.Status); err != nil {
			writeError(w, r, err)
			return
		}

		writeNoContent(w, r)
	}
}
