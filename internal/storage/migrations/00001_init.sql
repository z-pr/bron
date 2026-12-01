-- +goose Up

-- user specific
CREATE TABLE users(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	email VARCHAR(254) UNIQUE,
	phone_number VARCHAR(10) UNIQUE,
	password_hash TEXT,

	first_name VARCHAR(30),

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ,
    
    purge_at TIMESTAMPTZ
);

CREATE TABLE accounts(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE RESTRICT,

	balance NUMERIC(12, 2) NOT NULL CHECK (balance >= 0) DEFAULT 0
);

CREATE TABLE top_ups(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,

	amount NUMERIC(12, 2) NOT NULL CHECK (amount > 0),

	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE sessions(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

	token_hash TEXT NOT NULL UNIQUE,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at TIMESTAMPTZ,

	CHECK (expires_at > created_at)
);

CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);

-- +goose Down
DROP TABLE sessions;
DROP TABLE top_ups;
DROP TABLE accounts;
DROP TABLE users;

DROP TYPE user_role;
