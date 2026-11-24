-- +goose Up
CREATE EXTENSION btree_gist;

CREATE TYPE user_role AS ENUM ('user', 'admin');
CREATE TYPE room_class AS ENUM ('standard', 'plus', 'vip');
CREATE TYPE booking_status AS ENUM ('pending', 'confirmed', 'cancelled');
CREATE TYPE venue_status AS ENUM ('active', 'pasued', 'archived');

-- user specific
CREATE TABLE users(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	email VARCHAR(254) NOT NULL UNIQUE,
	phone_number VARCHAR(10) NOT NULL UNIQUE,
	password_hash TEXT NOT NULL,

	first_name VARCHAR(30) NOT NULL,

	role user_role NOT NULL DEFAULT 'user',

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ
);

CREATE TABLE accounts(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE RESTRICT,

	balance NUMERIC(12, 2) NOT NULL CHECK (balance >= 0) DEFAULT 0
);

CREATE TABLE top_ups(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,

	amount NUMERIC(12, 2) NOT NULL CHECK (amount > 0),

	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

	token_hash TEXT NOT NULL UNIQUE,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at TIMESTAMPTZ NOT NULL,
	last_active_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CHECK (expires_at > created_at)
);

CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);

-- carts
CREATE TABLE carts(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE
);

-- venue contacts
CREATE TABLE venue(
	id BIGSERIAL PRIMARY KEY,
	
);

CREATE TABLE contacts(
	id BIGSERIAL PRIMARY KEY,

	
);

-- bookings
CREATE TABLE bookings(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,

	status booking_status NOT NULL DEFAULT 'pending',

	total_price NUMERIC(12, 2) NOT NULL CHECK (total_price >= 0),

	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_bookings_user_created ON bookings(user_id, created_at DESC);

-- hotels
CREATE TABLE hotels(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	name VARCHAR(100) NOT NULL,
	description VARCHAR(1500),
	address VARCHAR(300) NOT NULL,
	city VARCHAR(100) NOT NULL,
	country VARCHAR(100) NOT NULL,

	phone_numbers VARCHAR(100)[5],
	emails VARCHAR(254)[5],
	website_urls VARCHAR(100)[5]
);

CREATE TABLE hotel_rooms(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	hotel_id UUID NOT NULL REFERENCES hotels(id) ON DELETE RESTRICT,

	room_number VARCHAR(20) NOT NULL,
	room_type room_class NOT NULL DEFAULT 'standard',
	capacity SMALLINT NOT NULL CHECK (capacity > 0),

	price_per_night NUMERIC(12, 2) NOT NULL CHECK (price_per_night >= 0),

	UNIQUE (hotel_id, room_number),
	UNIQUE (id, hotel_id)
);

CREATE TABLE hotel_bookings(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	booking_id UUID NOT NULL REFERENCES bookings(id) ON DELETE RESTRICT,

	hotel_name TEXT NOT NULL,
	room_number TEXT NOT NULL,

	total_price NUMERIC(12, 2) NOT NULL CHECK (total_price >= 0),

	check_in DATE NOT NULL,
	check_out DATE NOT NULL,

	status booking_status NOT NULL DEFAULT 'pending',

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CHECK (check_in < check_out)
);

-- cinemas
CREATE TABLE cinemas(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	name VARCHAR(100) NOT NULL,
	description VARCHAR(1500),
	address VARCHAR(300) NOT NULL,
	city VARCHAR(100) NOT NULL,
	country VARCHAR(100) NOT NULL,

	phone_numbers VARCHAR(100)[5],
	emails VARCHAR(254)[5],
	website_urls VARCHAR(100)[5]
);

CREATE TABLE cinema_halls(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	cinema_id UUID NOT NULL REFERENCES cinemas(id) ON DELETE RESTRICT,

	name VARCHAR(100) NOT NULL,

	UNIQUE (cinema_id, name),
	UNIQUE (id, cinema_id)
);

CREATE TABLE cinema_seats(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	hall_id UUID NOT NULL REFERENCES cinema_halls(id) ON DELETE RESTRICT,

	row_number SMALLINT NOT NULL CHECK (row_number > 0),
	seat_number SMALLINT NOT NULL CHECK (seat_number > 0),

	UNIQUE (hall_id, row_number, seat_number),
	UNIQUE (id, hall_id)
);

CREATE TABLE movies(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	title VARCHAR(200) NOT NULL,
	description VARCHAR(1500),

	duration_minutes SMALLINT NOT NULL CHECK (duration_minutes > 0)
);

CREATE TABLE screenings(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	movie_id UUID NOT NULL REFERENCES movies(id) ON DELETE RESTRICT,

	hall_id UUID NOT NULL REFERENCES cinema_halls(id) ON DELETE RESTRICT,

	starts_at TIMESTAMPTZ NOT NULL,
	ends_at TIMESTAMPTZ NOT NULL,

	CHECK (starts_at < ends_at)
);

CREATE INDEX idx_screenings_movie_starts ON screenings(movie_id, starts_at);
CREATE INDEX idx_screenings_hall_starts ON screenings(hall_id, starts_at);

CREATE TABLE cinema_bookings(
	id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

	booking_id UUID NOT NULL REFERENCES bookings(id) ON DELETE RESTRICT,

	cinema_name TEXT NOT NULL,
	movie_title TEXT NOT NULL,
	row_number SMALLINT NOT NULL,
	seat_number SMALLINT NOT NULL,

	status booking_status NOT NULL DEFAULT 'pending',

	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE cinema_bookings;
DROP TABLE screenings;
DROP TABLE cinema_seats;
DROP TABLE cinema_halls;
DROP TABLE movies;
DROP TABLE cinemas;

DROP TABLE hotel_bookings;
DROP TABLE hotel_rooms;
DROP TABLE hotels;

DROP TABLE bookings;

DROP TABLE sessions;
DROP TABLE carts;
DROP TABLE top_ups;
DROP TABLE accounts;
DROP TABLE users;

DROP TYPE booking_status;
DROP TYPE room_class;
DROP TYPE user_role;
DROP EXTENSION btree_gist;
