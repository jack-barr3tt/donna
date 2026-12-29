-- +goose Up

ALTER TABLE robots
  ADD COLUMN expires_at timestamptz;

UPDATE robots
SET revoked_at = now()
WHERE revoked_at IS NULL;

-- +goose Down

ALTER TABLE robots
  DROP COLUMN expires_at;
