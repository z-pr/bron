-- +goose Up

ALTER TABLE users ADD COLUMN purged_at TIMESTAMPTZ;

ALTER TABLE users ALTER COLUMN email DROP NOT NULL;
ALTER TABLE users ALTER COLUMN phone_number DROP NOT NULL;
ALTER TABLE users ALTER COLUMN password_hash DROP NOT NULL;

ALTER TABLE users ADD CONSTRAINT ck_users_purged_state CHECK (
	(purged_at IS NULL AND email IS NOT NULL AND phone_number IS NOT NULL AND password_hash IS NOT NULL)
	OR (purged_at IS NOT NULL AND purge_at IS NOT NULL AND email IS NULL AND phone_number IS NULL AND password_hash IS NULL)
);

CREATE INDEX idx_users_pending_purge ON users(purge_at)
	WHERE purge_at IS NOT NULL AND purged_at IS NULL;

-- +goose Down

DROP INDEX idx_users_pending_purge;
ALTER TABLE users DROP CONSTRAINT ck_users_purged_state;
ALTER TABLE users ALTER COLUMN password_hash SET NOT NULL;
ALTER TABLE users ALTER COLUMN phone_number SET NOT NULL;
ALTER TABLE users ALTER COLUMN email SET NOT NULL;
ALTER TABLE users DROP COLUMN purged_at;
