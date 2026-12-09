-- +goose Up

DROP TABLE revoked_jtis;

-- +goose Down

CREATE TABLE revoked_jtis(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	jti TEXT NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at TIMESTAMPTZ NOT NULL,

	CONSTRAINT uq_revoked_jtis_jti UNIQUE (jti),
	CONSTRAINT ck_revoked_jtis_ttl CHECK (expires_at > created_at)
);

CREATE INDEX idx_revoked_jtis_expires_at ON revoked_jtis(expires_at);
