-- +goose Up

ALTER TABLE activation_links ADD COLUMN secret_hash TEXT NOT NULL;
ALTER TABLE activation_links ADD CONSTRAINT ck_activation_links_secret_hash CHECK (secret_hash <> '');

-- +goose Down
ALTER TABLE activation_links DROP COLUMN secret_hash;
