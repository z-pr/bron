package service

import (
	"context"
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
) (domain.HotelRoom, error) {
	return s.r.GetRoomByID(ctx, id, hotelID)
}

func (s *HotelRoomService) GetRoomByIDForStaff(
	ctx context.Context,
	id, hotelID uuid.UUID,
) (domain.HotelRoom, error) {
	return s.r.GetRoomByIDForStaff(ctx, id, hotelID)
}

func (s *HotelRoomService) GetHotelRooms(
	ctx context.Context,
	hotelID uuid.UUID,
	offset, limit uint64,
	f domain.HotelRoomFilter,
) ([]domain.HotelRoom, error) {
	return s.r.GetHotelRooms(ctx, hotelID, offset, limit, f)
}

func (s *HotelRoomService) GetHotelRoomsForStaff(
	ctx context.Context,
	hotelID uuid.UUID,
	offset, limit uint64,
	f domain.HotelRoomFilter,
) ([]domain.HotelRoom, error) {
	return s.r.GetHotelRoomsForStaff(ctx, hotelID, offset, limit, f)
}

func (s *HotelRoomService) SetRoomStatus(
	ctx context.Context,
	actorID, id, hotelID uuid.UUID,
	status domain.RoomStatus,
) error {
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
