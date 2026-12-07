-- +goose Up

ALTER TABLE staff ADD COLUMN first_name TEXT NOT NULL DEFAULT '';
UPDATE staff SET first_name = login WHERE first_name = '';
ALTER TABLE staff ALTER COLUMN first_name DROP DEFAULT;
ALTER TABLE staff ADD COLUMN last_name TEXT;

ALTER TABLE staff ADD COLUMN status TEXT NOT NULL DEFAULT 'pending';
UPDATE staff SET status = 'activated' WHERE password_hash <> '';
ALTER TABLE staff ADD CONSTRAINT ck_staff_status CHECK (status IN ('pending', 'activated', 'blocked'));

CREATE TABLE activation_links(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	staff_id UUID NOT NULL REFERENCES staff(id) ON DELETE CASCADE,

	status TEXT NOT NULL DEFAULT 'pending',

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at TIMESTAMPTZ NOT NULL,
	activated_at TIMESTAMPTZ,

	CONSTRAINT ck_activation_links_status CHECK (status IN ('pending','activated','revoked')),
	CONSTRAINT ck_activation_links_ttl CHECK (expires_at > created_at),
	CONSTRAINT ck_activation_links_activated CHECK (status <> 'activated' OR activated_at IS NOT NULL)
);

CREATE INDEX idx_activation_links_staff_created ON activation_links(staff_id, created_at DESC);

CREATE TABLE revoked_jtis(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	jti TEXT NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at TIMESTAMPTZ NOT NULL,

	CONSTRAINT uq_revoked_jtis_jti UNIQUE (jti),
	CONSTRAINT ck_revoked_jtis_ttl CHECK (expires_at > created_at)
);

CREATE INDEX idx_revoked_jtis_expires_at ON revoked_jtis(expires_at);

-- +goose Down
DROP TABLE revoked_jtis;
DROP TABLE activation_links;
ALTER TABLE staff DROP COLUMN status;
ALTER TABLE staff DROP COLUMN first_name;
ALTER TABLE staff DROP COLUMN last_name;
