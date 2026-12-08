-- +goose Up

CREATE TABLE refunds(
	id UUID PRIMARY KEY DEFAULT uuidv7(),

	booking_id UUID NOT NULL REFERENCES bookings(id) ON DELETE RESTRICT,
	account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE RESTRICT,

	amount NUMERIC(12, 2) NOT NULL,

	created_at TIMESTAMPTZ NOT NULL DEFAULT now(),

	CONSTRAINT uq_refunds_booking_id UNIQUE (booking_id),
	CONSTRAINT ck_refunds_amount CHECK (amount > 0)
);

CREATE INDEX idx_refunds_account_id ON refunds(account_id, id DESC);

-- +goose Down

DROP TABLE refunds;
