-- +goose Up

ALTER TABLE devices ADD COLUMN revoked_at timestamptz;

-- +goose Down

ALTER TABLE devices DROP COLUMN revoked_at;
