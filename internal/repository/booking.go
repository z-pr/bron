package repository

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/z-pr/bron/internal/domain"
)

const bookingServiceFeeRate = 0.05

const (
	bookingColumns      = "b.id, b.user_id, b.kind, b.status, b.total_price, b.service_fee, b.created_at, b.updated_at, b.cancelled_at"
	hotelBookingColumns = bookingColumns + ", r.hotel_id, hb.room_id, hb.check_in, hb.check_out, hb.guests, hb.night_price"
)

type BookingRepository struct {
	p *pgxpool.Pool
}

func NewBookingRepository(p *pgxpool.Pool) BookingRepository {
	return BookingRepository{p}
}

func scanBooking(row pgx.Row) (domain.Booking, error) {
	var b domain.Booking

	if err := row.Scan(
		&b.ID,
		&b.UserID,
		&b.Kind,
		&b.Status,
		&b.TotalPrice,
		&b.ServiceFee,
		&b.CreatedAt,
		&b.UpdatedAt,
		&b.CancelledAt,
	); err != nil {
		return domain.Booking{}, err
	}

	return b, nil
}

func scanHotelBooking(row pgx.Row) (domain.HotelBooking, error) {
	var hb domain.HotelBooking

	if err := row.Scan(
		&hb.ID,
		&hb.UserID,
		&hb.Kind,
		&hb.Status,
		&hb.TotalPrice,
		&hb.ServiceFee,
		&hb.CreatedAt,
		&hb.UpdatedAt,
		&hb.CancelledAt,
		&hb.HotelID,
		&hb.RoomID,
		&hb.CheckIn,
		&hb.CheckOut,
		&hb.Guests,
		&hb.NightPrice,
	); err != nil {
		return domain.HotelBooking{}, err
	}

	return hb, nil
}

func (r *BookingRepository) CreateHotelBooking(
	ctx context.Context,
	c domain.HotelBookingCreate,
) (uuid.UUID, error) {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return uuid.Nil(), err
	}
	defer tx.Rollback(ctx)

	const selectRoom = `SELECT
		r.night_price,
		($2::date - $1::date),
		ROUND(r.night_price * ($2::date - $1::date) * $3::numeric, 2),
		ROUND(r.night_price * ($2::date - $1::date), 2) + ROUND(r.night_price * ($2::date - $1::date) * $3::numeric, 2),
		r.max_persons,
		r.status,
		h.status
	FROM hotel_rooms AS r
	JOIN hotels AS h ON r.hotel_id = h.id
	WHERE r.id = $4`

	var (
		nightPrice  float64
		nights      int32
		serviceFee  float64
		totalPrice  float64
		maxPersons  int16
		roomStatus  string
		hotelStatus string
	)

	err = tx.QueryRow(
		ctx,
		selectRoom,
		c.CheckIn,
		c.CheckOut,
		bookingServiceFeeRate,
		c.RoomID,
	).Scan(
		&nightPrice,
		&nights,
		&serviceFee,
		&totalPrice,
		&maxPersons,
		&roomStatus,
		&hotelStatus,
	)
	if err != nil {
		return uuid.Nil(), mapErr(err, ErrHotelRoomNotFound)
	}

	if nights <= 0 {
		return uuid.Nil(), ErrInvalidBookingDates
	}

	if roomStatus != string(domain.RoomActive) ||
		hotelStatus != string(domain.HotelActive) {
		return uuid.Nil(), ErrHotelRoomUnavailable
	}

	if c.Guests <= 0 || c.Guests > maxPersons {
		return uuid.Nil(), ErrGuestsExceedCapacity
	}

	const debitAccount = `UPDATE accounts AS a
		SET balance = a.balance - $2
		FROM users AS u
		WHERE a.user_id = $1
			AND u.id = a.user_id
			AND u.purge_at IS NULL
			AND a.balance >= $2
		RETURNING a.id`

	var accID uuid.UUID
	if err := tx.QueryRow(ctx, debitAccount, c.UserID, totalPrice).
		Scan(&accID); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil(), err
		}

		var exists int
		uerr := tx.QueryRow(
			ctx,
			"SELECT 1 FROM users WHERE id = $1 AND purge_at IS NULL",
			c.UserID,
		).Scan(&exists)
		if errors.Is(uerr, pgx.ErrNoRows) {
			return uuid.Nil(), ErrUserNotFound
		}
		if uerr != nil {
			return uuid.Nil(), uerr
		}

		return uuid.Nil(), ErrInsufficientFunds
	}

	const insertBooking = `INSERT INTO bookings (
		user_id, kind, status, total_price, service_fee
	) VALUES ($1, 'hotel', 'confirmed', $2, $3)
	RETURNING id`

	var bookingID uuid.UUID
	if err := tx.QueryRow(ctx, insertBooking, c.UserID, totalPrice, serviceFee).
		Scan(&bookingID); err != nil {
		return uuid.Nil(), err
	}

	const insertHotelBooking = `INSERT INTO hotel_bookings (
		booking_id, room_id, check_in, check_out, guests, night_price
	) VALUES ($1, $2, $3, $4, $5, $6)`

	if _, err := tx.Exec(
		ctx,
		insertHotelBooking,
		bookingID,
		c.RoomID,
		c.CheckIn,
		c.CheckOut,
		c.Guests,
		nightPrice,
	); err != nil {
		if pe, ok := errors.AsType[*pgconn.PgError](err); ok &&
			pe.Code == "23P01" &&
			pe.ConstraintName == "ex_hotel_bookings_room_dates" {
			return uuid.Nil(), ErrRoomAlreadyBooked
		}
		return uuid.Nil(), err
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil(), err
	}

	return bookingID, nil
}

func (r *BookingRepository) CancelHotelBooking(
	ctx context.Context,
	bookingID, userID uuid.UUID,
) error {
	tx, err := r.p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	const selectBooking = `SELECT b.status, b.total_price - b.service_fee, hb.check_in <= CURRENT_DATE
		FROM bookings AS b
		JOIN hotel_bookings AS hb ON hb.booking_id = b.id
		WHERE b.id = $1 AND b.user_id = $2 AND b.kind = 'hotel'
		FOR UPDATE`

	var (
		status           string
		refundAmount     float64
		onOrAfterCheckIn bool
	)

	if err := tx.QueryRow(ctx, selectBooking, bookingID, userID).
		Scan(&status, &refundAmount, &onOrAfterCheckIn); err != nil {
		return mapErr(err, ErrBookingNotFound)
	}

	if status != string(domain.BookingConfirmed) || onOrAfterCheckIn {
		return ErrBookingCannotCancel
	}

	if _, err := tx.Exec(
		ctx,
		"UPDATE bookings SET status = 'cancelled', cancelled_at = now() WHERE id = $1",
		bookingID,
	); err != nil {
		return err
	}

	if _, err := tx.Exec(
		ctx,
		"UPDATE hotel_bookings SET active = false WHERE booking_id = $1",
		bookingID,
	); err != nil {
		return err
	}

	var accID uuid.UUID
	if err := tx.QueryRow(
		ctx,
		"UPDATE accounts SET balance = balance + $2 WHERE user_id = $1 RETURNING id",
		userID,
		refundAmount,
	).Scan(&accID); err != nil {
		return err
	}

	if _, err := tx.Exec(
		ctx,
		"INSERT INTO refunds (booking_id, account_id, amount) VALUES ($1, $2, $3)",
		bookingID,
		accID,
		refundAmount,
	); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

func (r *BookingRepository) CompleteHotelBooking(
	ctx context.Context,
	bookingID uuid.UUID,
) error {
	const query = "UPDATE bookings SET status = 'completed' WHERE id = $1 AND kind = 'hotel' AND status = 'confirmed'"

	ct, err := r.p.Exec(ctx, query, bookingID)
	if err != nil {
		return err
	}

	if ct.RowsAffected() > 0 {
		return nil
	}

	var exists int
	err = r.p.QueryRow(
		ctx,
		"SELECT 1 FROM bookings WHERE id = $1 AND kind = 'hotel'",
		bookingID,
	).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrBookingNotFound
	}
	if err != nil {
		return err
	}

	return ErrBookingCannotComplete
}

func (r *BookingRepository) CompleteExpiredHotelBookings(
	ctx context.Context,
) (int64, error) {
	const query = `UPDATE bookings AS b
		SET status = 'completed'
		FROM hotel_bookings AS hb
		WHERE hb.booking_id = b.id
			AND b.kind = 'hotel'
			AND b.status = 'confirmed'
			AND hb.check_out <= CURRENT_DATE`

	ct, err := r.p.Exec(ctx, query)
	if err != nil {
		return 0, err
	}

	return ct.RowsAffected(), nil
}

func (r *BookingRepository) GetUserBookings(
	ctx context.Context,
	userID uuid.UUID,
	offset, limit uint64,
	f domain.BookingFilter,
) ([]domain.Booking, error) {
	const query = "SELECT " + bookingColumns + `
		FROM bookings AS b
		WHERE b.user_id = $1
			AND b.kind = ANY($2::text[])
			AND b.status = ANY($3::text[])
		ORDER BY b.id DESC
		OFFSET $4 LIMIT $5`

	return r.getBookings(ctx, query, &userID, offset, limit, f)
}

func (r *BookingRepository) GetBookings(
	ctx context.Context,
	offset, limit uint64,
	f domain.BookingFilter,
) ([]domain.Booking, error) {
	const query = "SELECT " + bookingColumns + `
		FROM bookings AS b
		WHERE ($1::uuid IS NULL OR b.user_id = $1)
			AND b.kind = ANY($2::text[])
			AND b.status = ANY($3::text[])
		ORDER BY b.id DESC
		OFFSET $4 LIMIT $5`

	return r.getBookings(ctx, query, nil, offset, limit, f)
}

func (r *BookingRepository) getBookings(
	ctx context.Context,
	query string,
	userID *uuid.UUID,
	offset, limit uint64,
	f domain.BookingFilter,
) ([]domain.Booking, error) {
	kinds := f.Kinds
	if len(kinds) == 0 {
		kinds = domain.BookingKindsAll
	}

	statuses := f.Statuses
	if len(statuses) == 0 {
		statuses = domain.BookingStatusesAll
	}

	bookings := make([]domain.Booking, 0, limit)

	rows, err := r.p.Query(ctx, query, userID, kinds, statuses, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		b, err := scanBooking(rows)
		if err != nil {
			return nil, err
		}

		bookings = append(bookings, b)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bookings, nil
}

func (r *BookingRepository) GetUserHotelBookingByID(
	ctx context.Context,
	bookingID, userID uuid.UUID,
) (domain.HotelBooking, error) {
	const query = "SELECT " + hotelBookingColumns + `
		FROM bookings AS b
		JOIN hotel_bookings AS hb ON hb.booking_id = b.id
		JOIN hotel_rooms AS r ON r.id = hb.room_id
		WHERE b.id = $1 AND b.user_id = $2 AND b.kind = 'hotel'`

	hb, err := scanHotelBooking(r.p.QueryRow(ctx, query, bookingID, userID))
	if err != nil {
		return domain.HotelBooking{}, mapErr(err, ErrBookingNotFound)
	}

	return hb, nil
}

func (r *BookingRepository) GetHotelBookingByID(
	ctx context.Context,
	bookingID uuid.UUID,
) (domain.HotelBooking, error) {
	const query = "SELECT " + hotelBookingColumns + `
		FROM bookings AS b
		JOIN hotel_bookings AS hb ON hb.booking_id = b.id
		JOIN hotel_rooms AS r ON r.id = hb.room_id
		WHERE b.id = $1 AND b.kind = 'hotel'`

	hb, err := scanHotelBooking(r.p.QueryRow(ctx, query, bookingID))
	if err != nil {
		return domain.HotelBooking{}, mapErr(err, ErrBookingNotFound)
	}

	return hb, nil
}

func (r *BookingRepository) GetHotelBookingsByHotelID(
	ctx context.Context,
	hotelID uuid.UUID,
	offset, limit uint64,
	statuses []domain.BookingStatus,
) ([]domain.HotelBooking, error) {
	const query = "SELECT " + hotelBookingColumns + `
		FROM bookings AS b
		JOIN hotel_bookings AS hb ON hb.booking_id = b.id
		JOIN hotel_rooms AS r ON r.id = hb.room_id
		WHERE r.hotel_id = $1 AND b.status = ANY($2::text[])
		ORDER BY b.id DESC
		OFFSET $3 LIMIT $4`

	return r.getHotelBookings(ctx, query, hotelID, offset, limit, statuses)
}

func (r *BookingRepository) GetHotelBookingsByRoomID(
	ctx context.Context,
	roomID uuid.UUID,
	offset, limit uint64,
	statuses []domain.BookingStatus,
) ([]domain.HotelBooking, error) {
	const query = "SELECT " + hotelBookingColumns + `
		FROM bookings AS b
		JOIN hotel_bookings AS hb ON hb.booking_id = b.id
		JOIN hotel_rooms AS r ON r.id = hb.room_id
		WHERE hb.room_id = $1 AND b.status = ANY($2::text[])
		ORDER BY b.id DESC
		OFFSET $3 LIMIT $4`

	return r.getHotelBookings(ctx, query, roomID, offset, limit, statuses)
}

func (r *BookingRepository) getHotelBookings(
	ctx context.Context,
	query string,
	targetID uuid.UUID,
	offset, limit uint64,
	statuses []domain.BookingStatus,
) ([]domain.HotelBooking, error) {
	if len(statuses) == 0 {
		statuses = domain.BookingStatusesAll
	}

	bookings := make([]domain.HotelBooking, 0, limit)

	rows, err := r.p.Query(ctx, query, targetID, statuses, offset, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		hb, err := scanHotelBooking(rows)
		if err != nil {
			return nil, err
		}

		bookings = append(bookings, hb)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return bookings, nil
}
