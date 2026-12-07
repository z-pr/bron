//go:build integration

package repository

import (
	"encoding/json/v2"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/z-pr/bron/internal/domain"
)

func TestStaffActivityCreateGetAndFilters(t *testing.T) {
	h := newHarness(t, liveTTL)
	sar := NewStaffActivityRepository(h.p)

	staff1 := h.employee(t, domain.RoleManager)
	staff2 := h.employee(t, domain.RoleAdmin)
	hotel1 := uuid.New()
	room1 := uuid.New()

	a1, err := sar.CreateActivity(h.ctx, domain.StaffActivityCreate{
		StaffID:    staff1,
		Action:     domain.ActivityCreate,
		EntityType: domain.EntityHotel,
		EntityID:   hotel1,
		Details: domain.HotelCreateDetails{
			Name:    "Grand Hotel",
			Country: "Russia",
			City:    "Moscow",
			Address: "Tverskaya 1",
		},
	})
	if err != nil {
		t.Fatalf("CreateActivity: %v", err)
	}

	time.Sleep(5 * time.Millisecond)

	newName := "Grand Hotel 2"
	a2, err := sar.CreateActivity(h.ctx, domain.StaffActivityCreate{
		StaffID:    staff1,
		Action:     domain.ActivityUpdate,
		EntityType: domain.EntityHotel,
		EntityID:   hotel1,
		Details: domain.HotelUpdateDetails{
			Name: &newName,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	time.Sleep(5 * time.Millisecond)

	a3, err := sar.CreateActivity(h.ctx, domain.StaffActivityCreate{
		StaffID:    staff2,
		Action:     domain.ActivityStatusChange,
		EntityType: domain.EntityHotelRoom,
		EntityID:   room1,
		Details:    nil,
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := sar.GetActivityByID(h.ctx, a1)
	if err != nil {
		t.Fatalf("GetActivityByID: %v", err)
	}
	if got.ID != a1 || got.StaffID != staff1 || got.Action != domain.ActivityCreate || got.EntityType != domain.EntityHotel || got.EntityID != hotel1 {
		t.Fatalf("unexpected activity: %+v", got)
	}

	var dec domain.HotelCreateDetails
	if err := json.Unmarshal(got.Details, &dec); err != nil {
		t.Fatalf("unmarshal details: %v", err)
	}
	if dec.Name != "Grand Hotel" || dec.City != "Moscow" {
		t.Fatalf("unexpected decoded details: %+v", dec)
	}

	gotNil, err := sar.GetActivityByID(h.ctx, a3)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotNil.Details) != "{}" {
		t.Fatalf("nil details stored as %s, want {}", string(gotNil.Details))
	}

	if _, err := sar.GetActivityByID(h.ctx, uuid.New()); !errors.Is(err, ErrStaffActivityNotFound) {
		t.Errorf("missing activity err = %v, want ErrStaffActivityNotFound", err)
	}

	all, err := sar.GetActivities(h.ctx, 0, ^uint64(0), domain.StaffActivityFilter{})
	if err != nil {
		t.Fatalf("GetActivities: %v", err)
	}
	if len(all) != 3 || all[0].ID != a3 || all[1].ID != a2 || all[2].ID != a1 {
		t.Fatalf("unexpected order: %+v", all)
	}

	byStaff, err := sar.GetActivities(h.ctx, 0, 10, domain.StaffActivityFilter{
		StaffID: &staff1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(byStaff) != 2 || byStaff[0].ID != a2 || byStaff[1].ID != a1 {
		t.Fatalf("byStaff = %+v", byStaff)
	}

	hotelType := domain.EntityHotel
	byEntity, err := sar.GetActivities(h.ctx, 0, 10, domain.StaffActivityFilter{
		EntityType: &hotelType,
		EntityID:   &hotel1,
		Actions:    []domain.StaffActivityAction{domain.ActivityUpdate},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(byEntity) != 1 || byEntity[0].ID != a2 {
		t.Fatalf("byEntity = %+v", byEntity)
	}

	var pgErr *pgconn.PgError
	if _, err := sar.CreateActivity(h.ctx, domain.StaffActivityCreate{
		StaffID:    staff1,
		Action:     "bad_action",
		EntityType: domain.EntityHotel,
		EntityID:   hotel1,
	}); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ck_staff_activities_action" {
		t.Errorf("invalid action err = %v, want ck_staff_activities_action", err)
	}

	if _, err := sar.CreateActivity(h.ctx, domain.StaffActivityCreate{
		StaffID:    staff1,
		Action:     domain.ActivityCreate,
		EntityType: "bad_entity",
		EntityID:   hotel1,
	}); !errors.As(err, &pgErr) || pgErr.ConstraintName != "ck_staff_activities_entity_type" {
		t.Errorf("invalid entity_type err = %v, want ck_staff_activities_entity_type", err)
	}

	if _, err := sar.CreateActivity(h.ctx, domain.StaffActivityCreate{
		StaffID:    uuid.New(),
		Action:     domain.ActivityCreate,
		EntityType: domain.EntityHotel,
		EntityID:   hotel1,
	}); !errors.As(err, &pgErr) || pgErr.Code != "23503" {
		t.Errorf("unknown staff err = %v, want 23503", err)
	}
}
