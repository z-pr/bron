package service

import (
	"context"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type HotelRepository interface {
	CreateHotel(context.Context, domain.HotelCreate) (uuid.UUID, error)
	UpdateHotel(context.Context, uuid.UUID, domain.HotelUpdate) error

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
	SetHotelStatus(context.Context, uuid.UUID, domain.HotelStatus) error

	CreateHotelContact(
		context.Context,
		domain.HotelContactCreate,
	) (uuid.UUID, error)

	GetHotelContacts(context.Context, uuid.UUID) ([]domain.HotelContact, error)
	GetHotelContactsForStaff(
		context.Context,
		uuid.UUID,
	) ([]domain.HotelContact, error)

	DeleteHotelContact(context.Context, uuid.UUID, uuid.UUID) error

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
	DeleteRoomClass(context.Context, uuid.UUID, uuid.UUID) error
}

type HotelService struct {
	r   HotelRepository
	act ActivityRecorder
}

func NewHotelService(
	r HotelRepository,
	act ActivityRecorder,
) HotelService {
	return HotelService{r: r, act: act}
}

func (s *HotelService) CreateHotel(
	ctx context.Context,
	actorID uuid.UUID,
	c domain.HotelCreate,
) (uuid.UUID, error) {
	c.CreatedBy = actorID

	id, err := s.r.CreateHotel(ctx, c)
	if err != nil {
		return uuid.Nil(), err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityCreate,
			EntityType: domain.EntityHotel,
			EntityID:   id,
			Details: domain.HotelCreateDetails{
				Name:    c.Name,
				Country: c.Country,
				City:    c.City,
				Address: c.Address,
			},
		})
	}

	return id, nil
}

func (s *HotelService) UpdateHotel(
	ctx context.Context,
	actorID, id uuid.UUID,
	u domain.HotelUpdate,
) error {
	if err := s.r.UpdateHotel(ctx, id, u); err != nil {
		return err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityUpdate,
			EntityType: domain.EntityHotel,
			EntityID:   id,
			Details:    domain.HotelUpdateDetails(u),
		})
	}

	return nil
}

func (s *HotelService) GetHotelByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.Hotel, error) {
	return s.r.GetHotelByID(ctx, id)
}

func (s *HotelService) GetHotelByIDForStaff(
	ctx context.Context,
	id uuid.UUID,
) (domain.Hotel, error) {
	return s.r.GetHotelByIDForStaff(ctx, id)
}

func (s *HotelService) GetHotels(
	ctx context.Context,
	offset, limit uint64,
	f domain.HotelFilter,
) ([]domain.Hotel, error) {
	return s.r.GetHotels(ctx, offset, limit, f)
}

func (s *HotelService) GetHotelsForStaff(
	ctx context.Context,
	offset, limit uint64,
	f domain.HotelFilter,
) ([]domain.Hotel, error) {
	return s.r.GetHotelsForStaff(ctx, offset, limit, f)
}

func (s *HotelService) SetHotelStatus(
	ctx context.Context,
	actorID, id uuid.UUID,
	status domain.HotelStatus,
) error {
	if err := s.r.SetHotelStatus(ctx, id, status); err != nil {
		return err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityStatusChange,
			EntityType: domain.EntityHotel,
			EntityID:   id,
			Details:    domain.HotelStatusDetails{Status: status},
		})
	}

	return nil
}

func (s *HotelService) CreateHotelContact(
	ctx context.Context,
	actorID uuid.UUID,
	c domain.HotelContactCreate,
) (uuid.UUID, error) {
	c.CreatedBy = actorID

	id, err := s.r.CreateHotelContact(ctx, c)
	if err != nil {
		return uuid.Nil(), err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityCreate,
			EntityType: domain.EntityHotelContact,
			EntityID:   id,
			Details: domain.HotelContactCreateDetails{
				HotelID: c.HotelID,
				Kind:    c.Kind,
				Value:   c.Value,
			},
		})
	}

	return id, nil
}

func (s *HotelService) GetHotelContacts(
	ctx context.Context,
	hotelID uuid.UUID,
) ([]domain.HotelContact, error) {
	return s.r.GetHotelContacts(ctx, hotelID)
}

func (s *HotelService) GetHotelContactsForStaff(
	ctx context.Context,
	hotelID uuid.UUID,
) ([]domain.HotelContact, error) {
	return s.r.GetHotelContactsForStaff(ctx, hotelID)
}

func (s *HotelService) DeleteHotelContact(
	ctx context.Context,
	actorID, id, hotelID uuid.UUID,
) error {
	if err := s.r.DeleteHotelContact(ctx, id, hotelID); err != nil {
		return err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityDelete,
			EntityType: domain.EntityHotelContact,
			EntityID:   id,
			Details:    domain.HotelContactDeleteDetails{HotelID: hotelID},
		})
	}

	return nil
}

func (s *HotelService) CreateRoomClass(
	ctx context.Context,
	actorID, hotelID uuid.UUID,
	name string,
) (uuid.UUID, error) {
	id, err := s.r.CreateRoomClass(ctx, hotelID, actorID, name)
	if err != nil {
		return uuid.Nil(), err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityCreate,
			EntityType: domain.EntityHotelRoomClass,
			EntityID:   id,
			Details: domain.HotelRoomClassCreateDetails{
				HotelID: hotelID,
				Name:    name,
			},
		})
	}

	return id, nil
}

func (s *HotelService) GetRoomClasses(
	ctx context.Context,
	hotelID uuid.UUID,
) ([]domain.HotelRoomClass, error) {
	return s.r.GetRoomClasses(ctx, hotelID)
}

func (s *HotelService) GetRoomClassesForStaff(
	ctx context.Context,
	hotelID uuid.UUID,
) ([]domain.HotelRoomClass, error) {
	return s.r.GetRoomClassesForStaff(ctx, hotelID)
}

func (s *HotelService) DeleteRoomClass(
	ctx context.Context,
	actorID, id, hotelID uuid.UUID,
) error {
	if err := s.r.DeleteRoomClass(ctx, id, hotelID); err != nil {
		return err
	}

	if s.act != nil {
		s.act.Record(ctx, domain.StaffActivityCreate{
			StaffID:    actorID,
			Action:     domain.ActivityDelete,
			EntityType: domain.EntityHotelRoomClass,
			EntityID:   id,
			Details:    domain.HotelRoomClassDeleteDetails{HotelID: hotelID},
		})
	}

	return nil
}
