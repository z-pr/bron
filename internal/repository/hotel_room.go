package repository

import (
	"context"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/z-pr/bron/internal/domain"
)

const (
	hotelRoomColumns      = "id, hotel_id, class_id, name, max_persons, night_price, status, created_at, updated_at"
	hotelRoomStaffColumns = hotelRoomColumns + ", created_by"
)

func scanHotelRoom(row pgx.Row) (domain.HotelRoom, error) {
	var rm domain.HotelRoom

	if err := row.Scan(
		&rm.ID,
		&rm.HotelID,
		&rm.ClassID,
		&rm.Name,
		&rm.MaxPersons,
		&rm.NightPrice,
		&rm.Status,
		&rm.CreatedAt,
		&rm.UpdatedAt,
	); err != nil {
		return domain.HotelRoom{}, err
	}

	return rm, nil
}

func scanHotelRoomForStaff(row pgx.Row) (domain.HotelRoom, error) {
	var rm domain.HotelRoom

	if err := row.Scan(
		&rm.ID,
		&rm.HotelID,
		&rm.ClassID,
		&rm.Name,
		&rm.MaxPersons,
		&rm.NightPrice,
		&rm.Status,
		&rm.CreatedAt,
		&rm.UpdatedAt,
		&rm.CreatedBy,
	); err != nil {
		return domain.HotelRoom{}, err
	}

	return rm, nil
}

func (r *HotelRepository) CreateRoom(
	ctx context.Context,
	c domain.HotelRoomCreate,
) (uuid.UUID, error) {
	const query = `INSERT INTO hotel_rooms (hotel_id, class_id, name, max_persons, night_price, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id`

	var id uuid.UUID
	if err := r.p.QueryRow(
		ctx,
		query,
		c.HotelID,
		c.ClassID,
		c.Name,
		c.MaxPersons,
		c.NightPrice,
		c.CreatedBy,
	).Scan(&id); err != nil {
		return uuid.Nil(), err
	}

	return id, nil
}

func (r *HotelRepository) UpdateRoom(
	ctx context.Context,
	id, hotelID uuid.UUID,
	u domain.HotelRoomUpdate,
) error {
	const query = `UPDATE hotel_rooms SET
		class_id = COALESCE($3, class_id),
		name = COALESCE($4, name),
		max_persons = COALESCE($5, max_persons),
		night_price = COALESCE($6, night_price)
		WHERE id = $1 AND hotel_id = $2`

	ct, err := r.p.Exec(
		ctx,
		query,
		id,
		hotelID,
		u.ClassID,
		u.Name,
		u.MaxPersons,
		u.NightPrice,
	)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrHotelRoomNotFound
	}

	return nil
}

func (r *HotelRepository) GetRoomByID(
	ctx context.Context,
	id, hotelID uuid.UUID,
) (domain.HotelRoom, error) {
	rm, err := scanHotelRoom(
		r.p.QueryRow(
			ctx,
			"SELECT "+hotelRoomColumns+" FROM hotel_rooms WHERE id = $1 AND hotel_id = $2",
			id,
			hotelID,
		),
	)
	if err != nil {
		return domain.HotelRoom{}, mapErr(err, ErrHotelRoomNotFound)
	}

	return rm, nil
}

func (r *HotelRepository) GetRoomByIDForStaff(
	ctx context.Context,
	id, hotelID uuid.UUID,
) (domain.HotelRoom, error) {
	rm, err := scanHotelRoomForStaff(
		r.p.QueryRow(
			ctx,
			"SELECT "+hotelRoomStaffColumns+" FROM hotel_rooms WHERE id = $1 AND hotel_id = $2",
			id,
			hotelID,
		),
	)
	if err != nil {
		return domain.HotelRoom{}, mapErr(err, ErrHotelRoomNotFound)
	}

	return rm, nil
}

func (r *HotelRepository) GetHotelRooms(
	ctx context.Context,
	hotelID uuid.UUID,
	offset, limit uint64,
	f domain.HotelRoomFilter,
) ([]domain.HotelRoom, error) {
	return r.getHotelRooms(ctx, hotelRoomColumns, hotelID, offset, limit, f, scanHotelRoom)
}

func (r *HotelRepository) GetHotelRoomsForStaff(
	ctx context.Context,
	hotelID uuid.UUID,
	offset, limit uint64,
	f domain.HotelRoomFilter,
) ([]domain.HotelRoom, error) {
	return r.getHotelRooms(ctx, hotelRoomStaffColumns, hotelID, offset, limit, f, scanHotelRoomForStaff)
}

func (r *HotelRepository) getHotelRooms(
	ctx context.Context,
	cols string,
	hotelID uuid.UUID,
	offset, limit uint64,
	f domain.HotelRoomFilter,
	scan func(pgx.Row) (domain.HotelRoom, error),
) ([]domain.HotelRoom, error) {
	query := "SELECT " + cols + `
		FROM hotel_rooms
		WHERE hotel_id = $1
			AND ($2::uuid IS NULL OR class_id = $2)
			AND ($3::smallint IS NULL OR max_persons >= $3)
			AND ($4::numeric IS NULL OR night_price >= $4)
			AND ($5::numeric IS NULL OR night_price <= $5)
			AND status = ANY($6::text[])
		ORDER BY created_at DESC
		OFFSET $7 LIMIT $8`

	if limit > maxPageCap {
		limit = maxPageCap
	}

	if offset > maxPageOffset {
		offset = maxPageOffset
	}

	statuses := f.Statuses
	if len(statuses) == 0 {
		statuses = domain.RoomStatusesAll
	}

	rooms := make([]domain.HotelRoom, 0, limit)

	rows, err := r.p.Query(
		ctx,
		query,
		hotelID,
		f.ClassID,
		f.MinPersons,
		f.MinPrice,
		f.MaxPrice,
		statuses,
		offset,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		rm, err := scan(rows)
		if err != nil {
			return nil, err
		}

		rooms = append(rooms, rm)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return rooms, nil
}

func (r *HotelRepository) SetRoomStatus(
	ctx context.Context,
	id, hotelID uuid.UUID,
	status domain.RoomStatus,
) error {
	const query = "UPDATE hotel_rooms SET status = $3 WHERE id = $1 AND hotel_id = $2"

	ct, err := r.p.Exec(ctx, query, id, hotelID, status)
	if err != nil {
		return err
	}

	if ct.RowsAffected() == 0 {
		return ErrHotelRoomNotFound
	}

	return nil
}
