-- +goose Up

CREATE TABLE hotels(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	name TEXT NOT NULL,
	country TEXT NOT NULL,
	city TEXT NOT NULL,
	address TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'active',

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT ck_hotels_name CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
	CONSTRAINT ck_hotels_country CHECK (char_length(btrim(country)) BETWEEN 1 AND 100),
	CONSTRAINT ck_hotels_city CHECK (char_length(btrim(city)) BETWEEN 1 AND 100),
	CONSTRAINT ck_hotels_address CHECK (char_length(btrim(address)) BETWEEN 1 AND 250),
	CONSTRAINT ck_hotels_status CHECK (status IN ('active', 'unavailable', 'archived'))
);

CREATE INDEX idx_hotels_country_city ON hotels(country, city);
CREATE INDEX idx_hotels_status ON hotels(status);

CREATE TRIGGER trg_hotels_updated_at BEFORE UPDATE ON hotels
	FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

CREATE TABLE hotel_contacts(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	hotel_id UUID NOT NULL REFERENCES hotels(id) ON DELETE CASCADE,

	kind TEXT NOT NULL,
	value TEXT NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT uq_hotel_contacts_hotel_kind_value UNIQUE (hotel_id, kind, value),
	CONSTRAINT ck_hotel_contacts_kind CHECK (kind IN ('phone', 'email', 'weburl')),
	CONSTRAINT ck_hotel_contacts_value CHECK (char_length(btrim(value)) BETWEEN 1 AND 254)
);

CREATE INDEX idx_hotel_contacts_hotel_id ON hotel_contacts(hotel_id);

CREATE TABLE hotel_room_classes(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	hotel_id UUID NOT NULL REFERENCES hotels(id) ON DELETE CASCADE,

	name TEXT NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT uq_hotel_room_classes_hotel_name UNIQUE (hotel_id, name),
	CONSTRAINT uq_hotel_room_classes_hotel_id UNIQUE (hotel_id, id),
	CONSTRAINT ck_hotel_room_classes_name CHECK (char_length(btrim(name)) BETWEEN 1 AND 50)
);

CREATE INDEX idx_hotel_room_classes_hotel_id ON hotel_room_classes(hotel_id);

CREATE TABLE hotel_rooms(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	hotel_id UUID NOT NULL REFERENCES hotels(id) ON DELETE CASCADE,
	class_id UUID NOT NULL,

	name TEXT NOT NULL,
	max_persons SMALLINT NOT NULL,
	night_price NUMERIC(12, 2) NOT NULL,
	status TEXT NOT NULL DEFAULT 'active',

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT uq_hotel_rooms_hotel_name UNIQUE (hotel_id, name),
	CONSTRAINT fk_hotel_rooms_class FOREIGN KEY (hotel_id, class_id) REFERENCES hotel_room_classes(hotel_id, id) ON DELETE CASCADE,
	CONSTRAINT ck_hotel_rooms_name CHECK (char_length(btrim(name)) BETWEEN 1 AND 50),
	CONSTRAINT ck_hotel_rooms_max_persons CHECK (max_persons > 0),
	CONSTRAINT ck_hotel_rooms_night_price CHECK (night_price > 0),
	CONSTRAINT ck_hotel_rooms_status CHECK (status IN ('active', 'unavailable', 'archived'))
);

CREATE INDEX idx_hotel_rooms_hotel_id ON hotel_rooms(hotel_id);
CREATE INDEX idx_hotel_rooms_hotel_status ON hotel_rooms(hotel_id, status);

CREATE TRIGGER trg_hotel_rooms_updated_at BEFORE UPDATE ON hotel_rooms
	FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

-- +goose Down
DROP TABLE hotel_rooms;
DROP TABLE hotel_room_classes;
DROP TABLE hotel_contacts;
DROP TABLE hotels;
