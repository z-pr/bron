package service

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"uuid"

	"github.com/z-pr/bron/internal/domain"
)

type fakeStaffActivityRepo struct {
	createID  uuid.UUID
	createErr error
	gotCreate domain.StaffActivityCreate
	activity  domain.StaffActivity
	getErr    error
	list      []domain.StaffActivity
	listErr   error
}

func (f *fakeStaffActivityRepo) CreateActivity(
	_ context.Context,
	c domain.StaffActivityCreate,
) (uuid.UUID, error) {
	f.gotCreate = c
	return f.createID, f.createErr
}

func (f *fakeStaffActivityRepo) GetActivityByID(
	context.Context,
	uuid.UUID,
) (domain.StaffActivity, error) {
	return f.activity, f.getErr
}

func (f *fakeStaffActivityRepo) GetActivities(
	context.Context,
	uint64,
	uint64,
	domain.StaffActivityFilter,
) ([]domain.StaffActivity, error) {
	return f.list, f.listErr
}

type fakeActivityRecorder struct {
	recorded []domain.StaffActivityCreate
}

func (f *fakeActivityRecorder) Record(
	_ context.Context,
	c domain.StaffActivityCreate,
) {
	f.recorded = append(f.recorded, c)
}

type fakeHotelRepo struct {
	createHotelID uuid.UUID
	createErr     error
	gotCreate     domain.HotelCreate
	updateErr     error
	statusErr     error
	contactID     uuid.UUID
	contactErr    error
	gotContact    domain.HotelContactCreate
	delContactErr error
	classID       uuid.UUID
	classErr      error
	gotClassBy    uuid.UUID
	delClassErr   error
	hotel         domain.Hotel
	hotels        []domain.Hotel
	contacts      []domain.HotelContact
	classes       []domain.HotelRoomClass
}

func (f *fakeHotelRepo) CreateHotel(
	_ context.Context,
	c domain.HotelCreate,
) (uuid.UUID, error) {
	f.gotCreate = c
	return f.createHotelID, f.createErr
}

func (f *fakeHotelRepo) UpdateHotel(
	context.Context,
	uuid.UUID,
	domain.HotelUpdate,
) error {
	return f.updateErr
}

func (f *fakeHotelRepo) GetHotelByID(
	context.Context,
	uuid.UUID,
) (domain.Hotel, error) {
	return f.hotel, nil
}

func (f *fakeHotelRepo) GetHotelByIDForStaff(
	context.Context,
	uuid.UUID,
) (domain.Hotel, error) {
	return f.hotel, nil
}

func (f *fakeHotelRepo) GetHotels(
	context.Context,
	uint64,
	uint64,
	domain.HotelFilter,
) ([]domain.Hotel, error) {
	return f.hotels, nil
}

func (f *fakeHotelRepo) GetHotelsForStaff(
	context.Context,
	uint64,
	uint64,
	domain.HotelFilter,
) ([]domain.Hotel, error) {
	return f.hotels, nil
}

func (f *fakeHotelRepo) SetHotelStatus(
	context.Context,
	uuid.UUID,
	domain.HotelStatus,
) error {
	return f.statusErr
}

func (f *fakeHotelRepo) CreateHotelContact(
	_ context.Context,
	c domain.HotelContactCreate,
) (uuid.UUID, error) {
	f.gotContact = c
	return f.contactID, f.contactErr
}

func (f *fakeHotelRepo) GetHotelContacts(
	context.Context,
	uuid.UUID,
) ([]domain.HotelContact, error) {
	return f.contacts, nil
}

func (f *fakeHotelRepo) GetHotelContactsForStaff(
	context.Context,
	uuid.UUID,
) ([]domain.HotelContact, error) {
	return f.contacts, nil
}

func (f *fakeHotelRepo) DeleteHotelContact(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) error {
	return f.delContactErr
}

func (f *fakeHotelRepo) CreateRoomClass(
	_ context.Context,
	_ uuid.UUID,
	createdBy uuid.UUID,
	_ string,
) (uuid.UUID, error) {
	f.gotClassBy = createdBy
	return f.classID, f.classErr
}

func (f *fakeHotelRepo) GetRoomClasses(
	context.Context,
	uuid.UUID,
) ([]domain.HotelRoomClass, error) {
	return f.classes, nil
}

func (f *fakeHotelRepo) GetRoomClassesForStaff(
	context.Context,
	uuid.UUID,
) ([]domain.HotelRoomClass, error) {
	return f.classes, nil
}

func (f *fakeHotelRepo) DeleteRoomClass(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) error {
	return f.delClassErr
}

type fakeHotelRoomRepo struct {
	createID  uuid.UUID
	createErr error
	gotCreate domain.HotelRoomCreate
	updateErr error
	statusErr error
	room      domain.HotelRoom
	rooms     []domain.HotelRoom
}

func (f *fakeHotelRoomRepo) CreateRoom(
	_ context.Context,
	c domain.HotelRoomCreate,
) (uuid.UUID, error) {
	f.gotCreate = c
	return f.createID, f.createErr
}

func (f *fakeHotelRoomRepo) UpdateRoom(
	context.Context,
	uuid.UUID,
	uuid.UUID,
	domain.HotelRoomUpdate,
) error {
	return f.updateErr
}

func (f *fakeHotelRoomRepo) GetRoomByID(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) (domain.HotelRoom, error) {
	return f.room, nil
}

func (f *fakeHotelRoomRepo) GetRoomByIDForStaff(
	context.Context,
	uuid.UUID,
	uuid.UUID,
) (domain.HotelRoom, error) {
	return f.room, nil
}

func (f *fakeHotelRoomRepo) GetHotelRooms(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
	domain.HotelRoomFilter,
) ([]domain.HotelRoom, error) {
	return f.rooms, nil
}

func (f *fakeHotelRoomRepo) GetHotelRoomsForStaff(
	context.Context,
	uuid.UUID,
	uint64,
	uint64,
	domain.HotelRoomFilter,
) ([]domain.HotelRoom, error) {
	return f.rooms, nil
}

func (f *fakeHotelRoomRepo) SetRoomStatus(
	context.Context,
	uuid.UUID,
	uuid.UUID,
	domain.RoomStatus,
) error {
	return f.statusErr
}

func TestStaffActivityServiceRecordSwallowsError(t *testing.T) {
	repo := &fakeStaffActivityRepo{createErr: errors.New("db down")}
	svc := NewStaffActivityService(repo)

	in := domain.StaffActivityCreate{
		StaffID:    uuid.New(),
		Action:     domain.ActivityCreate,
		EntityType: domain.EntityHotel,
		EntityID:   uuid.New(),
		Details:    domain.HotelStatusDetails{Status: domain.HotelActive},
	}

	svc.Record(context.Background(), in)

	if repo.gotCreate.StaffID != in.StaffID || repo.gotCreate.Action != in.Action {
		t.Fatalf("unexpected repo create input: %+v", repo.gotCreate)
	}
}

func TestHotelServiceRecordsActivities(t *testing.T) {
	actorID := uuid.New()
	hotelID := uuid.New()
	contactID := uuid.New()
	classID := uuid.New()

	repo := &fakeHotelRepo{
		createHotelID: hotelID,
		contactID:     contactID,
		classID:       classID,
	}
	rec := &fakeActivityRecorder{}
	svc := NewHotelService(repo, rec, nil)
	ctx := context.Background()

	gotHotelID, err := svc.CreateHotel(ctx, actorID, domain.HotelCreate{
		Name: "Grand", Country: "RU", City: "Moscow", Address: "Tverskaya 1",
	})
	if err != nil || gotHotelID != hotelID {
		t.Fatalf("CreateHotel = (%s, %v)", gotHotelID, err)
	}
	if repo.gotCreate.CreatedBy != actorID {
		t.Fatalf("CreatedBy = %s, want %s", repo.gotCreate.CreatedBy, actorID)
	}

	if err := svc.UpdateHotel(ctx, actorID, hotelID, domain.HotelUpdate{
		Name: domain.Some("Grand 2"),
	}); err != nil {
		t.Fatal(err)
	}

	if err := svc.SetHotelStatus(ctx, actorID, hotelID, domain.HotelUnavailable); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateHotelContact(ctx, actorID, domain.HotelContactCreate{
		HotelID: hotelID,
		Kind:    domain.HotelContactPhone,
		Value:   "+79161234567",
	}); err != nil {
		t.Fatal(err)
	}
	if repo.gotContact.CreatedBy != actorID {
		t.Fatalf("contact CreatedBy = %s, want %s", repo.gotContact.CreatedBy, actorID)
	}

	if err := svc.DeleteHotelContact(ctx, actorID, contactID, hotelID); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.CreateRoomClass(ctx, actorID, hotelID, "Standard"); err != nil {
		t.Fatal(err)
	}
	if repo.gotClassBy != actorID {
		t.Fatalf("room class CreatedBy = %s, want %s", repo.gotClassBy, actorID)
	}

	if err := svc.DeleteRoomClass(ctx, actorID, classID, hotelID); err != nil {
		t.Fatal(err)
	}

	want := []domain.StaffActivityCreate{
		{
			StaffID: actorID, Action: domain.ActivityCreate, EntityType: domain.EntityHotel, EntityID: hotelID,
			Details: domain.HotelCreateDetails{Name: "Grand", Country: "RU", City: "Moscow", Address: "Tverskaya 1"},
		},
		{
			StaffID: actorID, Action: domain.ActivityUpdate, EntityType: domain.EntityHotel, EntityID: hotelID,
			Details: domain.HotelUpdateDetails{Name: domain.Some("Grand 2")},
		},
		{
			StaffID: actorID, Action: domain.ActivityStatusChange, EntityType: domain.EntityHotel, EntityID: hotelID,
			Details: domain.HotelStatusDetails{Status: domain.HotelUnavailable},
		},
		{
			StaffID: actorID, Action: domain.ActivityCreate, EntityType: domain.EntityHotelContact, EntityID: contactID,
			Details: domain.HotelContactCreateDetails{HotelID: hotelID, Kind: domain.HotelContactPhone, Value: "+79161234567"},
		},
		{
			StaffID: actorID, Action: domain.ActivityDelete, EntityType: domain.EntityHotelContact, EntityID: contactID,
			Details: domain.HotelContactDeleteDetails{HotelID: hotelID},
		},
		{
			StaffID: actorID, Action: domain.ActivityCreate, EntityType: domain.EntityHotelRoomClass, EntityID: classID,
			Details: domain.HotelRoomClassCreateDetails{HotelID: hotelID, Name: "Standard"},
		},
		{
			StaffID: actorID, Action: domain.ActivityDelete, EntityType: domain.EntityHotelRoomClass, EntityID: classID,
			Details: domain.HotelRoomClassDeleteDetails{HotelID: hotelID},
		},
	}

	if !reflect.DeepEqual(rec.recorded, want) {
		t.Fatalf("recorded = %#v\nwant %#v", rec.recorded, want)
	}

	repo.updateErr = errors.New("boom")
	rec.recorded = nil
	if err := svc.UpdateHotel(ctx, actorID, hotelID, domain.HotelUpdate{Name: domain.Some("Grand 2")}); err == nil {
		t.Fatal("expected error")
	}
	if len(rec.recorded) != 0 {
		t.Fatalf("recorded on error: %+v", rec.recorded)
	}
}

func TestHotelRoomServiceRecordsActivities(t *testing.T) {
	actorID := uuid.New()
	hotelID := uuid.New()
	classID := uuid.New()
	roomID := uuid.New()

	repo := &fakeHotelRoomRepo{createID: roomID}
	rec := &fakeActivityRecorder{}
	svc := NewHotelRoomService(repo, rec)
	ctx := context.Background()

	gotID, err := svc.CreateRoom(ctx, actorID, domain.HotelRoomCreate{
		HotelID:    hotelID,
		ClassID:    classID,
		Name:       "101",
		MaxPersons: 2,
		NightPrice: 4500,
	})
	if err != nil || gotID != roomID {
		t.Fatalf("CreateRoom = (%s, %v)", gotID, err)
	}
	if repo.gotCreate.CreatedBy != actorID {
		t.Fatalf("CreatedBy = %s, want %s", repo.gotCreate.CreatedBy, actorID)
	}

	if err := svc.UpdateRoom(ctx, actorID, roomID, hotelID, domain.HotelRoomUpdate{
		NightPrice: domain.Some(5000.0),
	}); err != nil {
		t.Fatal(err)
	}

	if err := svc.SetRoomStatus(ctx, actorID, roomID, hotelID, domain.RoomArchived); err != nil {
		t.Fatal(err)
	}

	want := []domain.StaffActivityCreate{
		{
			StaffID: actorID, Action: domain.ActivityCreate, EntityType: domain.EntityHotelRoom, EntityID: roomID,
			Details: domain.HotelRoomCreateDetails{
				HotelID: hotelID, ClassID: classID, Name: "101", MaxPersons: 2, NightPrice: 4500,
			},
		},
		{
			StaffID: actorID, Action: domain.ActivityUpdate, EntityType: domain.EntityHotelRoom, EntityID: roomID,
			Details: domain.HotelRoomUpdateDetails{HotelID: hotelID, NightPrice: domain.Some(5000.0)},
		},
		{
			StaffID: actorID, Action: domain.ActivityStatusChange, EntityType: domain.EntityHotelRoom, EntityID: roomID,
			Details: domain.HotelRoomStatusDetails{HotelID: hotelID, Status: domain.RoomArchived},
		},
	}

	if !reflect.DeepEqual(rec.recorded, want) {
		t.Fatalf("recorded = %#v\nwant %#v", rec.recorded, want)
	}

	repo.statusErr = errors.New("boom")
	rec.recorded = nil
	if err := svc.SetRoomStatus(ctx, actorID, roomID, hotelID, domain.RoomActive); err == nil {
		t.Fatal("expected error")
	}
	if len(rec.recorded) != 0 {
		t.Fatalf("recorded on error: %+v", rec.recorded)
	}
}
