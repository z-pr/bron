package repository

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

const (
	hotelColumns      = "id, name, country, city, address, status, created_at, updated_at"
	hotelStaffColumns = hotelColumns + ", created_by"
)

type HotelRepository struct {
	p *pgxpool.Pool
}

func NewHotelRepository(p *pgxpool.Pool) HotelRepository {
	return HotelRepository{p}
}

func scanHotel(row pgx.Row) (domain.Hotel, error) {
	var h domain.Hotel

	if err := row.Scan(
		&h.ID,
		&h.Name,
		&h.Country,
		&h.City,
		&h.Address,
		&h.Status,
		&h.CreatedAt,
		&h.UpdatedAt,
	); err != nil {
		return domain.Hotel{}, err
	}

	return h, nil
}

func scanHotelForStaff(row pgx.Row) (domain.Hotel, error) {
	var h domain.Hotel

	if err := row.Scan(
		&h.ID,
		&h.Name,
		&h.Country,
		&h.City,
		&h.Address,
		&h.Status,
		&h.CreatedAt,
		&h.UpdatedAt,
		&h.CreatedBy,
	); err != nil {
		return domain.Hotel{}, err
	}

	return h, nil
}

func (r *HotelRepository) CreateHotel(
	ctx context.Context,
	c domain.HotelCreate,
) (uuid.UUID, error) {
	const query = `INSERT INTO hotels (name, country, city, address, created_by)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id`

	var id uuid.UUID
	if err := r.p.QueryRow(ctx, query, c.Name, c.Country, c.City, c.Address, c.CreatedBy).
		Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *HotelRepository) UpdateHotel(
	ctx context.Context,
	id uuid.UUID,
	u domain.HotelUpdate,
) error {
	const query = `UPDATE hotels SET
		name = COALESCE($2, name),
		country = COALESCE($3, country),
		city = COALESCE($4, city),
		address = COALESCE($5, address)
		WHERE id = $1`

	ct, err := r.p.Exec(ctx, query, id, u.Name, u.Country, u.City, u.Address)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrHotelNotFound
	}

	return nil
}

func (r *HotelRepository) GetHotelByID(
	ctx context.Context,
	id uuid.UUID,
) (domain.Hotel, error) {
	h, err := scanHotel(
		r.p.QueryRow(
			ctx,
			"SELECT "+hotelColumns+" FROM hotels WHERE id = $1",
			id,
		),
	)
	if err != nil {
		return domain.Hotel{}, mapErr(err, ErrHotelNotFound)
	}

	return h, nil
}

func (r *HotelRepository) GetHotelByIDForStaff(
	ctx context.Context,
	id uuid.UUID,
) (domain.Hotel, error) {
	h, err := scanHotelForStaff(
		r.p.QueryRow(
			ctx,
			"SELECT "+hotelStaffColumns+" FROM hotels WHERE id = $1",
			id,
		),
	)
	if err != nil {
		return domain.Hotel{}, mapErr(err, ErrHotelNotFound)
	}

	return h, nil
}

func (r *HotelRepository) GetHotels(
	ctx context.Context,
	offset, limit uint64,
	f domain.HotelFilter,
) ([]domain.Hotel, error) {
	return r.getHotels(ctx, hotelColumns, offset, limit, f, scanHotel)
}

func (r *HotelRepository) GetHotelsForStaff(
	ctx context.Context,
	offset, limit uint64,
	f domain.HotelFilter,
) ([]domain.Hotel, error) {
	return r.getHotels(ctx, hotelStaffColumns, offset, limit, f, scanHotelForStaff)
}

func (r *HotelRepository) getHotels(
	ctx context.Context,
	cols string,
	offset, limit uint64,
	f domain.HotelFilter,
	scan func(pgx.Row) (domain.Hotel, error),
) ([]domain.Hotel, error) {
	query := "SELECT " + cols + `
		FROM hotels
		WHERE ($1::text IS NULL OR country = $1)
			AND ($2::text IS NULL OR city = $2)
			AND status = ANY($3::text[])
		ORDER BY created_at DESC
		OFFSET $4 LIMIT $5`

	if limit > maxPageCap {
		limit = maxPageCap
	}

	if offset > maxPageOffset {
		offset = maxPageOffset
	}

	statuses := f.Statuses
	if len(statuses) == 0 {
		statuses = domain.HotelStatusesAll
	}

	hotels := make([]domain.Hotel, 0, limit)

	rows, err := r.p.Query(
		ctx,
		query,
		f.Country,
		f.City,
		statuses,
		offset,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		h, err := scan(rows)
		if err != nil {
			return nil, err
		}

		hotels = append(hotels, h)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return hotels, nil
}

func (r *HotelRepository) SetHotelStatus(
	ctx context.Context,
	id uuid.UUID,
	status domain.HotelStatus,
) error {
	const query = "UPDATE hotels SET status = $2 WHERE id = $1"

	ct, err := r.p.Exec(ctx, query, id, status)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrHotelNotFound
	}

	return nil
}

func (r *HotelRepository) CreateHotelContact(
	ctx context.Context,
	c domain.HotelContactCreate,
) (uuid.UUID, error) {
	const query = `INSERT INTO hotel_contacts (hotel_id, kind, value, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id`

	var id uuid.UUID
	if err := r.p.QueryRow(ctx, query, c.HotelID, c.Kind, c.Value, c.CreatedBy).
		Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *HotelRepository) GetHotelContacts(
	ctx context.Context,
	hotelID uuid.UUID,
) ([]domain.HotelContact, error) {
	return r.getHotelContacts(ctx, "id, hotel_id, kind, value, created_at", hotelID, false)
}

func (r *HotelRepository) GetHotelContactsForStaff(
	ctx context.Context,
	hotelID uuid.UUID,
) ([]domain.HotelContact, error) {
	return r.getHotelContacts(ctx, "id, hotel_id, kind, value, created_at, created_by", hotelID, true)
}

func (r *HotelRepository) getHotelContacts(
	ctx context.Context,
	cols string,
	hotelID uuid.UUID,
	withCreator bool,
) ([]domain.HotelContact, error) {
	query := "SELECT " + cols + `
		FROM hotel_contacts
		WHERE hotel_id = $1
		ORDER BY created_at ASC`

	rows, err := r.p.Query(ctx, query, hotelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contacts []domain.HotelContact

	for rows.Next() {
		var c domain.HotelContact

		if withCreator {
			err = rows.Scan(
				&c.ID,
				&c.HotelID,
				&c.Kind,
				&c.Value,
				&c.CreatedAt,
				&c.CreatedBy,
			)
		} else {
			err = rows.Scan(
				&c.ID,
				&c.HotelID,
				&c.Kind,
				&c.Value,
				&c.CreatedAt,
			)
		}
		if err != nil {
			return nil, err
		}

		contacts = append(contacts, c)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return contacts, nil
}

func (r *HotelRepository) DeleteHotelContact(
	ctx context.Context,
	id, hotelID uuid.UUID,
) error {
	const query = "DELETE FROM hotel_contacts WHERE id = $1 AND hotel_id = $2"

	ct, err := r.p.Exec(ctx, query, id, hotelID)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrHotelContactNotFound
	}

	return nil
}

func (r *HotelRepository) CreateRoomClass(
	ctx context.Context,
	hotelID, createdBy uuid.UUID,
	name string,
) (uuid.UUID, error) {
	const query = `INSERT INTO hotel_room_classes (hotel_id, name, created_by)
		VALUES ($1, $2, $3)
		RETURNING id`

	var id uuid.UUID
	if err := r.p.QueryRow(ctx, query, hotelID, name, createdBy).Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *HotelRepository) GetRoomClasses(
	ctx context.Context,
	hotelID uuid.UUID,
) ([]domain.HotelRoomClass, error) {
	return r.getRoomClasses(ctx, "id, hotel_id, name, created_at", hotelID, false)
}

func (r *HotelRepository) GetRoomClassesForStaff(
	ctx context.Context,
	hotelID uuid.UUID,
) ([]domain.HotelRoomClass, error) {
	return r.getRoomClasses(ctx, "id, hotel_id, name, created_at, created_by", hotelID, true)
}

func (r *HotelRepository) getRoomClasses(
	ctx context.Context,
	cols string,
	hotelID uuid.UUID,
	withCreator bool,
) ([]domain.HotelRoomClass, error) {
	query := "SELECT " + cols + `
		FROM hotel_room_classes
		WHERE hotel_id = $1
		ORDER BY name ASC`

	rows, err := r.p.Query(ctx, query, hotelID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var classes []domain.HotelRoomClass

	for rows.Next() {
		var c domain.HotelRoomClass

		if withCreator {
			err = rows.Scan(
				&c.ID,
				&c.HotelID,
				&c.Name,
				&c.CreatedAt,
				&c.CreatedBy,
			)
		} else {
			err = rows.Scan(
				&c.ID,
				&c.HotelID,
				&c.Name,
				&c.CreatedAt,
			)
		}
		if err != nil {
			return nil, err
		}

		classes = append(classes, c)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return classes, nil
}

func (r *HotelRepository) DeleteRoomClass(
	ctx context.Context,
	id, hotelID uuid.UUID,
) error {
	const query = "DELETE FROM hotel_room_classes WHERE id = $1 AND hotel_id = $2"

	ct, err := r.p.Exec(ctx, query, id, hotelID)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrHotelRoomClassNotFound
	}

	return nil
}
