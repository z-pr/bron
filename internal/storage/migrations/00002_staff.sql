-- +goose Up

CREATE TABLE principals(
	id UUID PRIMARY KEY,

	kind TEXT NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT ck_principals_kind CHECK (kind IN ('user', 'staff'))
);

CREATE TABLE staff(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	login VARCHAR(50) NOT NULL,
	password_hash TEXT NOT NULL,

	role TEXT NOT NULL DEFAULT 'manager',

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT uq_staff_login UNIQUE (login),
	CONSTRAINT ck_staff_role CHECK (role IN ('admin', 'manager')),
	CONSTRAINT ck_staff_login CHECK (login ~ '^[a-z0-9._-]{3,50}$')
);

CREATE TRIGGER trg_staff_updated_at BEFORE UPDATE ON staff
	FOR EACH ROW EXECUTE FUNCTION touch_updated_at();

-- +goose StatementBegin
CREATE FUNCTION principals_sync() RETURNS trigger
	LANGUAGE plpgsql
	AS $$
	BEGIN
		IF (TG_OP = 'DELETE') THEN
			DELETE FROM principals WHERE id = OLD.id;
			RETURN OLD;
		END IF;

		INSERT INTO principals (id, kind) VALUES (NEW.id, TG_ARGV[0]);
		RETURN NEW;
	END;
	$$;
-- +goose StatementEnd

CREATE TRIGGER trg_users_principal AFTER INSERT OR DELETE ON users
	FOR EACH ROW EXECUTE FUNCTION principals_sync('user');

CREATE TRIGGER trg_staff_principal AFTER INSERT OR DELETE ON staff
	FOR EACH ROW EXECUTE FUNCTION principals_sync('staff');

INSERT INTO principals (id, kind)
	SELECT id, 'user' FROM users;

ALTER TABLE sessions RENAME COLUMN user_id TO principal_id;

ALTER TABLE sessions DROP CONSTRAINT sessions_user_id_fkey;

ALTER TABLE sessions
	ADD CONSTRAINT fk_sessions_principal
	FOREIGN KEY (principal_id) REFERENCES principals(id) ON DELETE CASCADE;

DROP INDEX idx_sessions_user_created;
CREATE INDEX idx_sessions_principal_created ON sessions(principal_id, created_at DESC);

-- +goose Down
DELETE FROM sessions WHERE principal_id IN (SELECT id FROM staff);

ALTER TABLE sessions DROP CONSTRAINT fk_sessions_principal;
ALTER TABLE sessions RENAME COLUMN principal_id TO user_id;

ALTER TABLE sessions
	ADD CONSTRAINT sessions_user_id_fkey
	FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

DROP INDEX idx_sessions_principal_created;
CREATE INDEX idx_sessions_user_created ON sessions(user_id, created_at DESC);

DROP TABLE staff;
DROP TABLE principals;

DROP TRIGGER trg_users_principal ON users;
DROP FUNCTION principals_sync();
