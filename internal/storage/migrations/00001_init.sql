-- +goose Up
CREATE TABLE IF NOT EXISTS users(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	email VARCHAR(254) NOT NULL,
	phone_number CHAR(10) NOT NULL,

	first_name VARCHAR(30) NOT NULL,

	role TEXT NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS bookings(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,

	booking_type TEXT NOT NULL,

	total_price NUMERIC(12, 2) NOT NULL CHECK (total_price >= 0),

	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_bookings_user_created ON bookings(user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS users;

DROP TABLE IF EXISTS bookings;
DROP INDEX IF EXISTS idx_bookings_user_created;
