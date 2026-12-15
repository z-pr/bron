package service

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
	"github.com/z-pr/bron/internal/sf"
	"github.com/z-pr/bron/pkg/validate"
)

type HotelCache interface {
	GetHotel(context.Context, uuid.UUID) (domain.Hotel, bool, error)
	SetHotel(context.Context, domain.Hotel) error

	GetHotels(
		context.Context,
		uint64,
		uint64,
		domain.HotelFilter,
	) ([]domain.Hotel, bool, error)

	SetHotels(
		context.Context,
		uint64,
		uint64,
		domain.HotelFilter,
		[]domain.Hotel,
	) error

	InvalidateHotel(context.Context, uuid.UUID) error
	InvalidateHotelsList(context.Context) error
}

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
	r     HotelRepository
	act   ActivityRecorder
	cache HotelCache
	sf    sf.Group[uuid.UUID, domain.Hotel]
	sfs   sf.Group[hotelsKey, []domain.Hotel]
}

func NewHotelService(
	r HotelRepository,
	act ActivityRecorder,
	cache HotelCache,
) HotelService {
	return HotelService{
		r:     r,
		act:   act,
		cache: cache,
		sf:    sf.NewGroup[uuid.UUID, domain.Hotel](),
		sfs:   sf.NewGroup[hotelsKey, []domain.Hotel](),
	}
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

	if s.cache != nil {
		if err := s.cache.InvalidateHotelsList(ctx); err != nil {
			slog.Warn("hotel list cache invalidation failed", "err", err)
		}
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

	s.sf.Forget(id)

	if s.cache != nil {
		if err := s.cache.InvalidateHotel(ctx, id); err != nil {
			slog.Warn("hotel cache invalidation failed", "err", err)
		}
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
	forStaff bool,
) (domain.Hotel, error) {
	if forStaff {
		return s.r.GetHotelByIDForStaff(ctx, id)
	}

	if s.cache != nil {
		h, ok, err := s.cache.GetHotel(ctx, id)
		if err != nil {
			slog.Warn("hotel cache get failed", "err", err)
		} else if ok {
			return h, nil
		}
	}

	newCtx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()

	h, err := s.sf.Do(ctx, id, func() (domain.Hotel, error) {
		h, err := s.r.GetHotelByID(newCtx, id)
		if err != nil {
			return domain.Hotel{}, err
		}

		if s.cache != nil {
			if err := s.cache.SetHotel(newCtx, h); err != nil {
				slog.Warn("hotel cache set failed", "err", err)
			}
		}

		return h, nil
	})
	if err != nil {
		return domain.Hotel{}, err
	}

	return h, nil
}

func (s *HotelService) GetHotels(
	ctx context.Context,
	offset, limit uint64,
	f domain.HotelFilter,
	forStaff bool,
) ([]domain.Hotel, error) {
	var fields []validate.FieldError

	offset, limit, fe := normalizePage(offset, limit)
	if fe != nil {
		fields = append(fields, *fe)
	}

	if len(f.Statuses) > 0 {
		normalized := make([]domain.HotelStatus, 0, len(f.Statuses))
		for _, raw := range f.Statuses {
			st := domain.HotelStatus(strings.TrimSpace(string(raw)))
			switch st {
			case domain.HotelActive,
				domain.HotelUnavailable,
				domain.HotelArchived:
				normalized = append(normalized, st)
			default:
				fields = append(
					fields,
					validate.FieldError{
						Field: "status",
						Code:  validate.CodeInvalidValue,
					},
				)
				normalized = nil
			}

			if normalized == nil {
				break
			}
		}

		f.Statuses = normalized
	}

	if len(fields) > 0 {
		return nil, validate.Fields(fields...)
	}

	if f.Country.Valid {
		if trimmed := strings.TrimSpace(f.Country.Val); trimmed != "" {
			f.Country = domain.Some(trimmed)
		} else {
			f.Country = domain.None[string]()
		}
	}

	if f.City.Valid {
		if trimmed := strings.TrimSpace(f.City.Val); trimmed != "" {
			f.City = domain.Some(trimmed)
		} else {
			f.City = domain.None[string]()
		}
	}

	if forStaff {
		return s.r.GetHotelsForStaff(ctx, offset, limit, f)
	}

	if s.cache != nil {
		hotels, ok, err := s.cache.GetHotels(ctx, offset, limit, f)
		if err != nil {
			slog.Warn("hotels cache get failed", "err", err)
		} else if ok {
			return hotels, nil
		}
	}

	k := newHotelsKey(offset, limit, f)

	newCtx, cancel := context.WithTimeout(context.Background(), time.Second*5)
	defer cancel()

	h, err := s.sfs.Do(ctx, k, func() ([]domain.Hotel, error) {
		h, err := s.r.GetHotels(newCtx, offset, limit, f)
		if err != nil {
			return nil, err
		}

		if s.cache != nil {
			if err := s.cache.SetHotels(
				newCtx,
				offset,
				limit,
				f,
				h,
			); err != nil {
				slog.Warn("hotels cache set failed", "err", err)
			}
		}

		return h, nil
	})
	if err != nil {
		return nil, err
	}

	return h, nil
}

func (s *HotelService) SetHotelStatus(
	ctx context.Context,
	actorID, id uuid.UUID,
	status domain.HotelStatus,
) error {
	if err := s.r.SetHotelStatus(ctx, id, status); err != nil {
		return err
	}

	s.sf.Forget(id)

	if s.cache != nil {
		if err := s.cache.InvalidateHotel(ctx, id); err != nil {
			slog.Warn("hotel cache invalidation failed", "err", err)
		}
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
	var (
		value string
		fe    *validate.FieldError
	)

	switch c.Kind {
	case domain.HotelContactPhone:
		value, fe = validate.HotelPhone("value", c.Value)
	case domain.HotelContactEmail:
		value, fe = validate.Email("value", c.Value)
	case domain.HotelContactWebURL:
		value, fe = validate.WebURL("value", c.Value, webURLMax)
	default:
		return uuid.Nil(), validate.Fields(validate.FieldError{
			Field: "kind",
			Code:  validate.CodeInvalidValue,
		})
	}
	if fe != nil {
		return uuid.Nil(), validate.Fields(*fe)
	}

	c.Value = value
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
	forStaff bool,
) ([]domain.HotelContact, error) {
	if forStaff {
		return s.r.GetHotelContactsForStaff(ctx, hotelID)
	}

	return s.r.GetHotelContacts(ctx, hotelID)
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
	forStaff bool,
) ([]domain.HotelRoomClass, error) {
	if forStaff {
		return s.r.GetRoomClassesForStaff(ctx, hotelID)
	}

	return s.r.GetRoomClasses(ctx, hotelID)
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

type hotelsKey struct {
	country  string
	city     string
	statuses string
	offset   uint64
	limit    uint64
}

func newHotelsKey(offset, limit uint64, f domain.HotelFilter) hotelsKey {
	statuses := make([]string, len(f.Statuses))
	for i := range f.Statuses {
		statuses[i] = string(f.Statuses[i])
	}

	slices.Sort(statuses)

	var country, city string

	if f.Country.Valid {
		country = f.Country.Val
	}

	if f.City.Valid {
		city = f.City.Val
	}

	return hotelsKey{
		offset:   offset,
		limit:    limit,
		country:  country,
		city:     city,
		statuses: strings.Join(statuses, ","),
	}
}
