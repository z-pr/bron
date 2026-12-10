package service

import (
	"context"
	"testing"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type fakeHotelCache struct {
	hotels     map[uuid.UUID]domain.Hotel
	listCached []domain.Hotel
	listHit    bool
	getCalls   int
	setCalls   int
	invHotel   int
	invList    int
}

func (f *fakeHotelCache) GetHotel(_ context.Context, id uuid.UUID) (domain.Hotel, bool, error) {
	f.getCalls++
	h, ok := f.hotels[id]
	return h, ok, nil
}

func (f *fakeHotelCache) SetHotel(_ context.Context, h domain.Hotel) error {
	f.setCalls++
	if f.hotels == nil {
		f.hotels = make(map[uuid.UUID]domain.Hotel)
	}
	f.hotels[h.ID] = h
	return nil
}

func (f *fakeHotelCache) GetHotels(
	context.Context, uint64, uint64, domain.HotelFilter,
) ([]domain.Hotel, bool, error) {
	return f.listCached, f.listHit, nil
}

func (f *fakeHotelCache) SetHotels(
	_ context.Context, _ uint64, _ uint64, _ domain.HotelFilter, hotels []domain.Hotel,
) error {
	f.listCached = hotels
	f.listHit = true
	return nil
}

func (f *fakeHotelCache) InvalidateHotel(context.Context, uuid.UUID) error {
	f.invHotel++
	return nil
}

func (f *fakeHotelCache) InvalidateHotelsList(context.Context) error {
	f.invList++
	return nil
}

type stubHotelReadRepo struct {
	fakeHotelRepo
	hotel     domain.Hotel
	hotels    []domain.Hotel
	getCalls  int
	listCalls int
}

func (s *stubHotelReadRepo) GetHotelByID(context.Context, uuid.UUID) (domain.Hotel, error) {
	s.getCalls++
	return s.hotel, nil
}

func (s *stubHotelReadRepo) GetHotelByIDForStaff(context.Context, uuid.UUID) (domain.Hotel, error) {
	s.getCalls++
	return s.hotel, nil
}

func (s *stubHotelReadRepo) GetHotels(
	context.Context, uint64, uint64, domain.HotelFilter,
) ([]domain.Hotel, error) {
	s.listCalls++
	return s.hotels, nil
}

func (s *stubHotelReadRepo) GetHotelsForStaff(
	context.Context, uint64, uint64, domain.HotelFilter,
) ([]domain.Hotel, error) {
	s.listCalls++
	return s.hotels, nil
}

func TestHotelServiceCachingAndInvalidation(t *testing.T) {
	id := uuid.New()
	actorID := uuid.New()
	repo := &stubHotelReadRepo{
		fakeHotelRepo: fakeHotelRepo{createHotelID: id},
		hotel:         domain.Hotel{ID: id, Name: "Plaza"},
		hotels:        []domain.Hotel{{ID: id, Name: "Plaza"}},
	}
	cache := &fakeHotelCache{}
	svc := NewHotelService(repo, nil, cache)
	ctx := context.Background()

	got, err := svc.GetHotelByID(ctx, id, false)
	if err != nil || got.Name != "Plaza" || repo.getCalls != 1 || cache.setCalls != 1 {
		t.Fatalf("first GetHotelByID: got=%+v err=%v repo=%d set=%d", got, err, repo.getCalls, cache.setCalls)
	}

	got, err = svc.GetHotelByID(ctx, id, false)
	if err != nil || got.Name != "Plaza" || repo.getCalls != 1 {
		t.Fatalf("second GetHotelByID should hit cache: got=%+v err=%v repo=%d", got, err, repo.getCalls)
	}

	if _, err := svc.GetHotelByID(ctx, id, true); err != nil || repo.getCalls != 2 {
		t.Fatalf("GetHotelByID(forStaff) must bypass cache: err=%v repo=%d", err, repo.getCalls)
	}

	list, err := svc.GetHotels(ctx, 0, 20, domain.HotelFilter{}, false)
	if err != nil || len(list) != 1 || repo.listCalls != 1 {
		t.Fatalf("first GetHotels: len=%d err=%v repo=%d", len(list), err, repo.listCalls)
	}

	list, err = svc.GetHotels(ctx, 0, 20, domain.HotelFilter{}, false)
	if err != nil || len(list) != 1 || repo.listCalls != 1 {
		t.Fatalf("second GetHotels should hit cache: len=%d err=%v repo=%d", len(list), err, repo.listCalls)
	}

	if _, err := svc.GetHotels(ctx, 0, 20, domain.HotelFilter{}, true); err != nil || repo.listCalls != 2 {
		t.Fatalf("GetHotels(forStaff) must bypass cache: err=%v repo=%d", err, repo.listCalls)
	}

	if _, err := svc.CreateHotel(ctx, actorID, domain.HotelCreate{
		Name: "New", Country: "RU", City: "Moscow", Address: "Tverskaya 1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateHotel(ctx, actorID, id, domain.HotelUpdate{Name: domain.Some("Upd")}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetHotelStatus(ctx, actorID, id, domain.HotelUnavailable); err != nil {
		t.Fatal(err)
	}
	if cache.invList != 1 || cache.invHotel != 2 {
		t.Fatalf("invalidations = (list=%d, hotel=%d), want (1, 2)", cache.invList, cache.invHotel)
	}
}
