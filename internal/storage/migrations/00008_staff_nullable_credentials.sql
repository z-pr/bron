-- +goose Up

ALTER TABLE staff ALTER COLUMN login DROP NOT NULL;
ALTER TABLE staff ALTER COLUMN password_hash DROP NOT NULL;

UPDATE staff SET password_hash = NULL WHERE status = 'pending' AND password_hash = '';

ALTER TABLE staff ADD CONSTRAINT ck_staff_activated_login
	CHECK (status = 'pending' OR login IS NOT NULL);
ALTER TABLE staff ADD CONSTRAINT ck_staff_activated_password_hash
	CHECK (status = 'pending' OR (password_hash IS NOT NULL AND password_hash <> ''));

-- +goose Down

ALTER TABLE staff DROP CONSTRAINT ck_staff_activated_password_hash;
ALTER TABLE staff DROP CONSTRAINT ck_staff_activated_login;

UPDATE staff SET login = 'pending_' || replace(id::text, '-', '') WHERE login IS NULL;
UPDATE staff SET password_hash = '' WHERE password_hash IS NULL;

ALTER TABLE staff ALTER COLUMN password_hash SET NOT NULL;
ALTER TABLE staff ALTER COLUMN login SET NOT NULL;
