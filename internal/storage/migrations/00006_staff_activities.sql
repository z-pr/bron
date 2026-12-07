-- +goose Up

CREATE TABLE staff_activities(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	staff_id UUID NOT NULL REFERENCES staff(id) ON DELETE RESTRICT,

	action TEXT NOT NULL,
	entity_type TEXT NOT NULL,
	entity_id UUID NOT NULL,

	details JSONB NOT NULL DEFAULT '{}'::jsonb,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT ck_staff_activities_action CHECK (action IN ('create', 'update', 'delete', 'status_change')),
	CONSTRAINT ck_staff_activities_entity_type CHECK (entity_type IN ('hotel', 'hotel_contact', 'hotel_room_class', 'hotel_room')),
	CONSTRAINT ck_staff_activities_details CHECK (jsonb_typeof(details) = 'object')
);

CREATE INDEX idx_staff_activities_staff_id ON staff_activities(staff_id, id DESC);
CREATE INDEX idx_staff_activities_entity_id ON staff_activities(entity_type, entity_id, id DESC);

-- +goose Down
DROP TABLE staff_activities;
