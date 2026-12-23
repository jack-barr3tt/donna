-- +goose Up

CREATE TABLE account (
  id uuid PRIMARY KEY,
  password_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX account_one_row ON account ((true));

CREATE TABLE sessions (
  id uuid PRIMARY KEY,
  refresh_token_hash text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz
);

ALTER TABLE devices DROP COLUMN api_key_hash;
ALTER TABLE devices DROP COLUMN revoked_at;

-- +goose Down

ALTER TABLE devices ADD COLUMN api_key_hash text;
ALTER TABLE devices ADD COLUMN revoked_at timestamptz;
UPDATE devices SET api_key_hash = id::text WHERE api_key_hash IS NULL;
ALTER TABLE devices ALTER COLUMN api_key_hash SET NOT NULL;
ALTER TABLE devices ADD CONSTRAINT devices_api_key_hash_key UNIQUE (api_key_hash);

DROP TABLE sessions;
DROP TABLE account;
