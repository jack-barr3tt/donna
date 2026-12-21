-- +goose Up

CREATE TABLE integration_credentials (
  integration text NOT NULL,
  name text NOT NULL,
  ciphertext bytea NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (integration, name)
);

-- +goose Down

DROP TABLE integration_credentials;
