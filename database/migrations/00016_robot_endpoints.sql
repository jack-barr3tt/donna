-- +goose Up

ALTER TABLE robots
  ADD COLUMN endpoints text[] NOT NULL DEFAULT '{}';

UPDATE robots
SET endpoints = ARRAY['CreateCapture', 'GetCapture']
WHERE revoked_at IS NULL;

-- +goose Down

ALTER TABLE robots
  DROP COLUMN endpoints;
