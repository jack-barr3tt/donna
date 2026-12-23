-- +goose Up

CREATE TABLE robots (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  credential_hash text NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now(),
  revoked_at timestamptz
);

-- +goose Down

DROP TABLE robots;
