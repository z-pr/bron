-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION touch_updated_at() RETURNS trigger
	LANGUAGE plpgsql
	AS $$
	BEGIN
		NEW.updated_at := now();
		RETURN NEW;
	END;
	$$;
-- +goose StatementEnd

-- user specific
CREATE TABLE users(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	email VARCHAR(254) NOT NULL,
	phone_number VARCHAR(10) NOT NULL,
	password_hash TEXT NOT NULL,
	first_name VARCHAR(30) NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	purge_at TIMESTAMPTZ,

	CONSTRAINT uq_users_email UNIQUE (email),
	CONSTRAINT uq_users_phone_number UNIQUE (phone_number),

	CONSTRAINT ck_users_email_format CHECK (email ~ '^[^@\s]+@[^@\s]+\.[^@\s]+$'),
	CONSTRAINT ck_users_phone_digits CHECK (phone_number ~ '^[0-9]{10}$'),
	CONSTRAINT ck_users_first_name CHECK (char_length(btrim(first_name)) BETWEEN 1 AND 30),

	CONSTRAINT ck_users_purge_after_created CHECK (purge_at IS NULL OR purge_at > created_at)
);

CREATE INDEX idx_users_purge_at ON users(purge_at) WHERE purge_at IS NULL;

CREATE TRIGGER trg_users_updated_at BEFORE UPDATE ON users
	FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

CREATE TABLE accounts(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,

	balance NUMERIC(12, 2) NOT NULL DEFAULT 0,

	CONSTRAINT uq_accounts_user_id UNIQUE (user_id),
	CONSTRAINT ck_accounts_balance CHECK (balance >= 0)
);

CREATE TABLE top_ups(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,

	amount NUMERIC(12, 2) NOT NULL CHECK (amount > 0),

	created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_top_ups_account_created ON top_ups(account_id, created_at DESC);

CREATE TABLE sessions(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,

	token_hash TEXT NOT NULL,

	ip INET NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	expires_at TIMESTAMPTZ NOT NULL,

	CONSTRAINT uq_sessions_token_hash UNIQUE (token_hash),
	CONSTRAINT ck_sessions_ttl CHECK (expires_at > created_at)
);

CREATE INDEX idx_sessions_user_created ON sessions(user_id, created_at DESC);
CREATE INDEX idx_sessions_expires_at ON sessions(expires_at);

-- +goose Down
DROP TABLE sessions;
DROP TABLE top_ups;
DROP TABLE accounts;
DROP TABLE users;
DROP FUNCTION touch_updated_at();
