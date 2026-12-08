-- +goose Up

CREATE EXTENSION IF NOT EXISTS btree_gist;

CREATE TABLE bookings(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,

	kind TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'confirmed',

	total_price NUMERIC(12, 2) NOT NULL,
	service_fee NUMERIC(12, 2) NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	cancelled_at TIMESTAMPTZ,

	CONSTRAINT uq_bookings_id_kind UNIQUE (id, kind),
	CONSTRAINT ck_bookings_kind CHECK (kind IN ('hotel')),
	CONSTRAINT ck_bookings_status CHECK (status IN ('confirmed', 'cancelled', 'completed')),
	CONSTRAINT ck_bookings_total_price CHECK (total_price > 0),
	CONSTRAINT ck_bookings_service_fee CHECK (service_fee >= 0 AND service_fee < total_price),
	CONSTRAINT ck_bookings_cancelled CHECK (
		(status = 'cancelled' AND cancelled_at IS NOT NULL)
		OR (status <> 'cancelled' AND cancelled_at IS NULL)
	)
);

CREATE INDEX idx_bookings_user_id ON bookings(user_id, id DESC);
CREATE INDEX idx_bookings_status ON bookings(status);

CREATE TRIGGER trg_bookings_updated_at BEFORE UPDATE ON bookings
	FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

CREATE TABLE hotel_bookings(
	booking_id UUID PRIMARY KEY,
	booking_kind TEXT NOT NULL DEFAULT 'hotel',

	room_id UUID NOT NULL REFERENCES hotel_rooms(id) ON DELETE RESTRICT,

	check_in DATE NOT NULL,
	check_out DATE NOT NULL,
	guests SMALLINT NOT NULL,
	night_price NUMERIC(12, 2) NOT NULL,
	active BOOLEAN NOT NULL DEFAULT true,

	CONSTRAINT ck_hotel_bookings_kind CHECK (booking_kind = 'hotel'),
	CONSTRAINT fk_hotel_bookings_booking FOREIGN KEY (booking_id, booking_kind)
		REFERENCES bookings(id, kind) ON DELETE CASCADE,
	CONSTRAINT ck_hotel_bookings_dates CHECK (check_out > check_in),
	CONSTRAINT ck_hotel_bookings_guests CHECK (guests > 0),
	CONSTRAINT ck_hotel_bookings_night_price CHECK (night_price > 0),
	CONSTRAINT ex_hotel_bookings_room_dates EXCLUDE USING gist (
		room_id WITH =,
		daterange(check_in, check_out, '[)') WITH &&
	) WHERE (active)
);

CREATE INDEX idx_hotel_bookings_room_dates ON hotel_bookings(room_id, check_in, check_out);

-- +goose Down

DROP TABLE hotel_bookings;
DROP TABLE bookings;
