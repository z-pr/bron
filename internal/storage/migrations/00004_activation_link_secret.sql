-- +goose Up

ALTER TABLE activation_links ADD COLUMN secret_hash TEXT;
UPDATE activation_links
	SET status = 'revoked', expires_at = created_at + interval '1 microsecond'
	WHERE status = 'pending' AND expires_at > now();
UPDATE activation_links SET secret_hash = 'legacy' WHERE secret_hash IS NULL;
ALTER TABLE activation_links ALTER COLUMN secret_hash SET NOT NULL;
ALTER TABLE activation_links ADD CONSTRAINT ck_activation_links_secret_hash CHECK (secret_hash <> '');

-- +goose Down
ALTER TABLE activation_links DROP COLUMN secret_hash;
