-- +goose Up

ALTER TABLE activation_links ADD COLUMN revoked_at TIMESTAMPTZ;

UPDATE activation_links
SET revoked_at = expires_at
WHERE status = 'revoked' AND revoked_at IS NULL;

ALTER TABLE activation_links ADD CONSTRAINT ck_activation_links_revoked CHECK (
	(status = 'revoked' AND revoked_at IS NOT NULL)
	OR (status <> 'revoked' AND revoked_at IS NULL)
);

-- +goose Down

ALTER TABLE activation_links DROP CONSTRAINT ck_activation_links_revoked;
ALTER TABLE activation_links DROP COLUMN revoked_at;
