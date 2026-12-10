package service

import (
	"context"
	"strings"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type HotelRoomRepository interface {
	CreateRoom(context.Context, domain.HotelRoomCreate) (uuid.UUID, error)

	UpdateRoom(
		context.Context,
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
		domain.RoomStatus,
	) error
}

type HotelRoomService struct {
	r   HotelRoomRepository
	act ActivityRecorder
}

func NewHotelRoomService(
	r HotelRoomRepository,
	act ActivityRecorder,
) HotelRoomService {
	return HotelRoomService{r: r, act: act}
}

func (s *HotelRoomService) CreateRoom(
	ctx context.Context,
	actorID uuid.UUID,
	c domain.HotelRoomCreate,
) (uuid.UUID, error) {
	var fields []FieldError

	name, fe := validTextField("name", c.Name, roomNameMax)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if c.MaxPersons <= 0 {
		fields = append(fields, FieldError{Field: "max_persons", Code: CodeTooSmall})
	}

	if c.NightPrice <= 0 {
		fields = append(fields, FieldError{Field: "night_price", Code: CodeTooSmall})
	}

	if len(fields) > 0 {
		return uuid.Nil(), invalidFields(fields...)
	}

	c.Name = name
	c.CreatedBy = actorID

	id, err := s.r.CreateRoom(ctx, c)
	if err != nil {
		return uuid.Nil(), err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityCreate,
			EntityType: domain.EntityHotelRoom,
			EntityID:   id,
			Details: domain.HotelRoomCreateDetails{
				HotelID:    c.HotelID,
				ClassID:    c.ClassID,
				Name:       c.Name,
				MaxPersons: c.MaxPersons,
				NightPrice: c.NightPrice,
			},
		})
	}

	return id, nil
}

func (s *HotelRoomService) UpdateRoom(
	ctx context.Context,
	actorID, id, hotelID uuid.UUID,
	u domain.HotelRoomUpdate,
) error {
	if !u.ClassID.Valid && !u.Name.Valid &&
		!u.MaxPersons.Valid && !u.NightPrice.Valid {
		return invalidFields(FieldError{Field: "body", Code: CodeEmptyUpdate})
	}

	var fields []FieldError

	if u.Name.Valid {
		v, fe := validTextField("name", u.Name.Val, roomNameMax)
		if fe != nil {
			fields = append(fields, *fe)
		} else {
			u.Name = domain.Some(v)
		}
	}

	if u.MaxPersons.Valid && u.MaxPersons.Val <= 0 {
		fields = append(fields, FieldError{Field: "max_persons", Code: CodeTooSmall})
	}

	if u.NightPrice.Valid && u.NightPrice.Val <= 0 {
		fields = append(fields, FieldError{Field: "night_price", Code: CodeTooSmall})
	}

	if len(fields) > 0 {
		return invalidFields(fields...)
	}

	if err := s.r.UpdateRoom(ctx, id, hotelID, u); err != nil {
		return err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityUpdate,
			EntityType: domain.EntityHotelRoom,
			EntityID:   id,
			Details: domain.HotelRoomUpdateDetails{
				HotelID:    hotelID,
				ClassID:    u.ClassID,
				Name:       u.Name,
				MaxPersons: u.MaxPersons,
				NightPrice: u.NightPrice,
			},
		})
	}

	return nil
}

func (s *HotelRoomService) GetRoomByID(
	ctx context.Context,
	id, hotelID uuid.UUID,
	forStaff bool,
) (domain.HotelRoom, error) {
	if forStaff {
		return s.r.GetRoomByIDForStaff(ctx, id, hotelID)
	}
	return s.r.GetRoomByID(ctx, id, hotelID)
}

func (s *HotelRoomService) GetHotelRooms(
	ctx context.Context,
	hotelID uuid.UUID,
	offset, limit uint64,
	f domain.HotelRoomFilter,
	forStaff bool,
) ([]domain.HotelRoom, error) {
	var fields []FieldError

	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if len(f.Statuses) > 0 {
		normalized := make([]domain.RoomStatus, 0, len(f.Statuses))
		for _, raw := range f.Statuses {
			st := domain.RoomStatus(strings.TrimSpace(string(raw)))
			switch st {
			case domain.RoomActive, domain.RoomUnavailable, domain.RoomArchived:
				normalized = append(normalized, st)
			default:
				fields = append(fields, FieldError{Field: "status", Code: CodeInvalidValue})
				normalized = nil
			}
			if normalized == nil {
				break
			}
		}
		f.Statuses = normalized
	}

	if f.MinPersons.Valid && f.MinPersons.Val <= 0 {
		fields = append(fields, FieldError{Field: "min_persons", Code: CodeTooSmall})
	}
	if f.MinPrice.Valid && f.MinPrice.Val <= 0 {
		fields = append(fields, FieldError{Field: "min_price", Code: CodeTooSmall})
	}
	if f.MaxPrice.Valid && f.MaxPrice.Val <= 0 {
		fields = append(fields, FieldError{Field: "max_price", Code: CodeTooSmall})
	}

	if len(fields) > 0 {
		return nil, invalidFields(fields...)
	}

	if forStaff {
		return s.r.GetHotelRoomsForStaff(ctx, hotelID, offset, limit, f)
	}
	return s.r.GetHotelRooms(ctx, hotelID, offset, limit, f)
}

func (s *HotelRoomService) SetRoomStatus(
	ctx context.Context,
	actorID, id, hotelID uuid.UUID,
	status domain.RoomStatus,
) error {
	switch status {
	case domain.RoomActive, domain.RoomUnavailable, domain.RoomArchived:
	default:
		return invalidFields(FieldError{Field: "status", Code: CodeInvalidValue})
	}

	if err := s.r.SetRoomStatus(ctx, id, hotelID, status); err != nil {
		return err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityStatusChange,
			EntityType: domain.EntityHotelRoom,
			EntityID:   id,
			Details: domain.HotelRoomStatusDetails{
				HotelID: hotelID,
				Status:  status,
			},
		})
	}

	return nil
}
