//go:build integration

package repository

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/domain"
)

func strPtr(s string) *string { return &s }

func TestHotelCRUDStatusAndFiltering(t *testing.T) {
	h := newHarness(t, liveTTL)
	hr := NewHotelRepository(h.p)
	staffID := h.employee(t, domain.RoleManager)

	h1, err := hr.CreateHotel(h.ctx, domain.HotelCreate{
		Name:      "Grand Plaza",
		Country:   "Russia",
		City:      "Moscow",
		Address:   "Tverskaya 1",
		CreatedBy: staffID,
	})
	if err != nil {
		t.Fatalf("CreateHotel: %v", err)
	}

	time.Sleep(5 * time.Millisecond)

	h2, err := hr.CreateHotel(h.ctx, domain.HotelCreate{
		Name:      "Sea Breeze",
		Country:   "Russia",
		City:      "Sochi",
		Address:   "Kurortny 10",
		CreatedBy: staffID,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := hr.GetHotelByID(h.ctx, h1)
	if err != nil {
		t.Fatalf("GetHotelByID: %v", err)
	}
	if got.ID != h1 || got.Name != "Grand Plaza" || got.Status != domain.HotelActive || got.CreatedBy != nil {
		t.Fatalf("unexpected hotel: %+v", got)
	}

	gotStaff, err := hr.GetHotelByIDForStaff(h.ctx, h1)
	if err != nil {
		t.Fatalf("GetHotelByIDForStaff: %v", err)
	}
	if gotStaff.CreatedBy == nil || *gotStaff.CreatedBy != staffID {
		t.Fatalf("GetHotelByIDForStaff CreatedBy = %v, want %s", gotStaff.CreatedBy, staffID)
	}

	if _, err := hr.GetHotelByID(h.ctx, uuid.New()); !errors.Is(err, ErrHotelNotFound) {
		t.Errorf("missing hotel err = %v, want ErrHotelNotFound", err)
	}

	if err := hr.UpdateHotel(h.ctx, h1, domain.HotelUpdate{
		Name: strPtr("Grand Plaza Updated"),
	}); err != nil {
		t.Fatalf("UpdateHotel: %v", err)
	}
	updated, err := hr.GetHotelByID(h.ctx, h1)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Grand Plaza Updated" || updated.City != "Moscow" || updated.Address != "Tverskaya 1" {
		t.Fatalf("partial update corrupted fields: %+v", updated)
	}
	if err := hr.UpdateHotel(h.ctx, uuid.New(), domain.HotelUpdate{Name: strPtr("X")}); !errors.Is(err, ErrHotelNotFound) {
		t.Errorf("missing update err = %v, want ErrHotelNotFound", err)
	}

	for _, status := range []domain.HotelStatus{domain.HotelUnavailable, domain.HotelArchived, domain.HotelActive} {
		if err := hr.SetHotelStatus(h.ctx, h2, status); err != nil {
			t.Fatalf("SetHotelStatus(%s): %v", status, err)
		}
		cur, err := hr.GetHotelByID(h.ctx, h2)
		if err != nil {
			t.Fatal(err)
		}
		if cur.Status != status {
			t.Errorf("status = %q, want %q", cur.Status, status)
		}
	}

	if err := hr.SetHotelStatus(h.ctx, h2, domain.HotelUnavailable); err != nil {
		t.Fatal(err)
	}

	var pgErr *pgconn.PgError
	if err := hr.SetHotelStatus(h.ctx, h2, "invalid"); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ck_hotels_status" {
		t.Errorf("invalid status err = %v, want ck_hotels_status", err)
	}
	if err := hr.SetHotelStatus(h.ctx, uuid.New(), domain.HotelArchived); !errors.Is(err, ErrHotelNotFound) {
		t.Errorf("missing status err = %v, want ErrHotelNotFound", err)
	}

	all, err := hr.GetHotels(h.ctx, 0, ^uint64(0), domain.HotelFilter{})
	if err != nil {
		t.Fatalf("GetHotels: %v", err)
	}
	if len(all) != 2 || all[0].ID != h2 || all[1].ID != h1 {
		t.Fatalf("unexpected all hotels: %+v", all)
	}
	if all[0].CreatedBy != nil || all[1].CreatedBy != nil {
		t.Fatalf("public GetHotels leaked created_by: %+v", all)
	}

	allStaff, err := hr.GetHotelsForStaff(h.ctx, 0, ^uint64(0), domain.HotelFilter{})
	if err != nil {
		t.Fatalf("GetHotelsForStaff: %v", err)
	}
	if len(allStaff) != 2 || allStaff[0].CreatedBy == nil || *allStaff[0].CreatedBy != staffID {
		t.Fatalf("unexpected GetHotelsForStaff: %+v", allStaff)
	}

	byCity, err := hr.GetHotels(h.ctx, 0, 10, domain.HotelFilter{
		Country: strPtr("Russia"),
		City:    strPtr("Moscow"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(byCity) != 1 || byCity[0].ID != h1 {
		t.Fatalf("unexpected city filter: %+v", byCity)
	}

	unavail, err := hr.GetHotels(h.ctx, 0, 10, domain.HotelFilter{
		Statuses: []domain.HotelStatus{domain.HotelUnavailable},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(unavail) != 1 || unavail[0].ID != h2 {
		t.Fatalf("unexpected status filter: %+v", unavail)
	}
}

func TestHotelContactsAndRoomClasses(t *testing.T) {
	h := newHarness(t, liveTTL)
	hr := NewHotelRepository(h.p)
	staffID := h.employee(t, domain.RoleManager)

	h1, err := hr.CreateHotel(h.ctx, domain.HotelCreate{
		Name: "H1", Country: "RU", City: "Moscow", Address: "Addr 1", CreatedBy: staffID,
	})
	if err != nil {
		t.Fatal(err)
	}
	h2, err := hr.CreateHotel(h.ctx, domain.HotelCreate{
		Name: "H2", Country: "RU", City: "Moscow", Address: "Addr 2", CreatedBy: staffID,
	})
	if err != nil {
		t.Fatal(err)
	}

	c1, err := hr.CreateHotelContact(h.ctx, domain.HotelContactCreate{
		HotelID:   h1,
		Kind:      domain.HotelContactPhone,
		Value:     "+79161234567",
		CreatedBy: staffID,
	})
	if err != nil {
		t.Fatalf("CreateHotelContact: %v", err)
	}
	if _, err := hr.CreateHotelContact(h.ctx, domain.HotelContactCreate{
		HotelID:   h1,
		Kind:      domain.HotelContactEmail,
		Value:     "info@hotel.test",
		CreatedBy: staffID,
	}); err != nil {
		t.Fatal(err)
	}

	var pgErr *pgconn.PgError
	if _, err := hr.CreateHotelContact(h.ctx, domain.HotelContactCreate{
		HotelID:   h1,
		Kind:      "telegram",
		Value:     "@hotel",
		CreatedBy: staffID,
	}); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ck_hotel_contacts_kind" {
		t.Errorf("invalid contact kind err = %v, want ck_hotel_contacts_kind", err)
	}

	contacts, err := hr.GetHotelContacts(h.ctx, h1)
	if err != nil {
		t.Fatal(err)
	}
	if len(contacts) != 2 || contacts[0].CreatedBy != nil {
		t.Fatalf("contacts = %+v", contacts)
	}

	staffContacts, err := hr.GetHotelContactsForStaff(h.ctx, h1)
	if err != nil {
		t.Fatal(err)
	}
	if len(staffContacts) != 2 || staffContacts[0].CreatedBy == nil || *staffContacts[0].CreatedBy != staffID {
		t.Fatalf("staffContacts = %+v", staffContacts)
	}

	if err := hr.DeleteHotelContact(h.ctx, c1, h2); !errors.Is(err, ErrHotelContactNotFound) {
		t.Errorf("cross-hotel delete err = %v, want ErrHotelContactNotFound", err)
	}
	if err := hr.DeleteHotelContact(h.ctx, c1, h1); err != nil {
		t.Fatalf("DeleteHotelContact: %v", err)
	}

	cls1, err := hr.CreateRoomClass(h.ctx, h1, staffID, "Standard")
	if err != nil {
		t.Fatalf("CreateRoomClass: %v", err)
	}
	if _, err := hr.CreateRoomClass(h.ctx, h2, staffID, "Standard"); err != nil {
		t.Fatalf("same class name in other hotel: %v", err)
	}
	if _, err := hr.CreateRoomClass(h.ctx, h1, staffID, "Standard"); !errors.As(err, &pgErr) || pgErr.ConstraintName != "uq_hotel_room_classes_hotel_name" {
		t.Errorf("duplicate class err = %v, want uq_hotel_room_classes_hotel_name", err)
	}

	classes, err := hr.GetRoomClasses(h.ctx, h1)
	if err != nil {
		t.Fatal(err)
	}
	if len(classes) != 1 || classes[0].ID != cls1 || classes[0].CreatedBy != nil {
		t.Fatalf("classes = %+v", classes)
	}

	staffClasses, err := hr.GetRoomClassesForStaff(h.ctx, h1)
	if err != nil {
		t.Fatal(err)
	}
	if len(staffClasses) != 1 || staffClasses[0].CreatedBy == nil || *staffClasses[0].CreatedBy != staffID {
		t.Fatalf("staffClasses = %+v", staffClasses)
	}

	if err := hr.DeleteRoomClass(h.ctx, cls1, h2); !errors.Is(err, ErrHotelRoomClassNotFound) {
		t.Errorf("cross-hotel delete class err = %v, want ErrHotelRoomClassNotFound", err)
	}
	if err := hr.DeleteRoomClass(h.ctx, cls1, h1); err != nil {
		t.Fatalf("DeleteRoomClass: %v", err)
	}
}

func TestHotelRoomsCRUDStatusAndFiltering(t *testing.T) {
	h := newHarness(t, liveTTL)
	hr := NewHotelRepository(h.p)
	staffID := h.employee(t, domain.RoleManager)

	h1, err := hr.CreateHotel(h.ctx, domain.HotelCreate{
		Name: "H1", Country: "RU", City: "Kazan", Address: "Bauman 1", CreatedBy: staffID,
	})
	if err != nil {
		t.Fatal(err)
	}
	h2, err := hr.CreateHotel(h.ctx, domain.HotelCreate{
		Name: "H2", Country: "RU", City: "Kazan", Address: "Bauman 2", CreatedBy: staffID,
	})
	if err != nil {
		t.Fatal(err)
	}

	stdID, err := hr.CreateRoomClass(h.ctx, h1, staffID, "Standard")
	if err != nil {
		t.Fatal(err)
	}
	plusID, err := hr.CreateRoomClass(h.ctx, h1, staffID, "Plus")
	if err != nil {
		t.Fatal(err)
	}
	otherClsID, err := hr.CreateRoomClass(h.ctx, h2, staffID, "Suite")
	if err != nil {
		t.Fatal(err)
	}

	var pgErr *pgconn.PgError
	if _, err := hr.CreateRoom(h.ctx, domain.HotelRoomCreate{
		HotelID:    h1,
		ClassID:    otherClsID,
		Name:       "Bad",
		MaxPersons: 2,
		NightPrice: 100,
		CreatedBy:  staffID,
	}); !errors.As(err, &pgErr) || pgErr.ConstraintName != "fk_hotel_rooms_class" {
		t.Errorf("cross-hotel class err = %v, want fk_hotel_rooms_class", err)
	}

	r1, err := hr.CreateRoom(h.ctx, domain.HotelRoomCreate{
		HotelID:    h1,
		ClassID:    stdID,
		Name:       "A-1",
		MaxPersons: 2,
		NightPrice: 3000,
		CreatedBy:  staffID,
	})
	if err != nil {
		t.Fatalf("CreateRoom: %v", err)
	}
	time.Sleep(5 * time.Millisecond)

	r2, err := hr.CreateRoom(h.ctx, domain.HotelRoomCreate{
		HotelID:    h1,
		ClassID:    plusID,
		Name:       "A-2",
		MaxPersons: 4,
		NightPrice: 6500.50,
		CreatedBy:  staffID,
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := hr.CreateRoom(h.ctx, domain.HotelRoomCreate{
		HotelID:    h1,
		ClassID:    stdID,
		Name:       "A-1",
		MaxPersons: 1,
		NightPrice: 1000,
		CreatedBy:  staffID,
	}); !errors.As(err, &pgErr) || pgErr.ConstraintName != "uq_hotel_rooms_hotel_name" {
		t.Errorf("duplicate room name err = %v, want uq_hotel_rooms_hotel_name", err)
	}

	got, err := hr.GetRoomByID(h.ctx, r1, h1)
	if err != nil {
		t.Fatalf("GetRoomByID: %v", err)
	}
	if got.ID != r1 || got.Status != domain.RoomActive || got.MaxPersons != 2 || got.CreatedBy != nil {
		t.Fatalf("unexpected room: %+v", got)
	}
	gotStaff, err := hr.GetRoomByIDForStaff(h.ctx, r1, h1)
	if err != nil {
		t.Fatalf("GetRoomByIDForStaff: %v", err)
	}
	if gotStaff.CreatedBy == nil || *gotStaff.CreatedBy != staffID {
		t.Fatalf("GetRoomByIDForStaff CreatedBy = %v, want %s", gotStaff.CreatedBy, staffID)
	}
	if _, err := hr.GetRoomByID(h.ctx, r1, h2); !errors.Is(err, ErrHotelRoomNotFound) {
		t.Errorf("wrong hotel GetRoomByID err = %v, want ErrHotelRoomNotFound", err)
	}

	newPrice := 3500.0
	if err := hr.UpdateRoom(h.ctx, r1, h1, domain.HotelRoomUpdate{
		NightPrice: &newPrice,
	}); err != nil {
		t.Fatalf("UpdateRoom: %v", err)
	}
	updated, err := hr.GetRoomByID(h.ctx, r1, h1)
	if err != nil {
		t.Fatal(err)
	}
	if updated.NightPrice != 3500 || updated.Name != "A-1" || updated.ClassID != stdID {
		t.Fatalf("unexpected room after update: %+v", updated)
	}

	if err := hr.SetRoomStatus(h.ctx, r1, h1, domain.RoomArchived); err != nil {
		t.Fatalf("SetRoomStatus: %v", err)
	}
	if err := hr.SetRoomStatus(h.ctx, r1, h1, domain.RoomUnavailable); err != nil {
		t.Fatal(err)
	}
	if err := hr.SetRoomStatus(h.ctx, r1, h2, domain.RoomActive); !errors.Is(err, ErrHotelRoomNotFound) {
		t.Errorf("wrong hotel status err = %v, want ErrHotelRoomNotFound", err)
	}

	all, err := hr.GetHotelRooms(h.ctx, h1, 0, ^uint64(0), domain.HotelRoomFilter{})
	if err != nil {
		t.Fatalf("GetHotelRooms: %v", err)
	}
	if len(all) != 2 || all[0].ID != r2 || all[1].ID != r1 || all[0].CreatedBy != nil {
		t.Fatalf("unexpected rooms: %+v", all)
	}

	allStaff, err := hr.GetHotelRoomsForStaff(h.ctx, h1, 0, ^uint64(0), domain.HotelRoomFilter{})
	if err != nil {
		t.Fatalf("GetHotelRoomsForStaff: %v", err)
	}
	if len(allStaff) != 2 || allStaff[0].CreatedBy == nil || *allStaff[0].CreatedBy != staffID {
		t.Fatalf("unexpected GetHotelRoomsForStaff: %+v", allStaff)
	}

	minPersons := int16(3)
	minPrice := 4000.0
	maxPrice := 7000.0
	filtered, err := hr.GetHotelRooms(h.ctx, h1, 0, 10, domain.HotelRoomFilter{
		ClassID:    &plusID,
		MinPersons: &minPersons,
		MinPrice:   &minPrice,
		MaxPrice:   &maxPrice,
		Statuses:   []domain.RoomStatus{domain.RoomActive},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(filtered) != 1 || filtered[0].ID != r2 {
		t.Fatalf("unexpected filtered rooms: %+v", filtered)
	}
}
