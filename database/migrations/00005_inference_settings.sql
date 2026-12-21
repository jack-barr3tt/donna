-- +goose Up

CREATE TABLE inference_settings (
  id boolean PRIMARY KEY DEFAULT true CHECK (id),
  chat_base_url text NOT NULL,
  chat_model text NOT NULL,
  vision boolean NOT NULL,
  embedding_base_url text NOT NULL,
  embedding_model text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE app_secrets (
  name text PRIMARY KEY,
  ciphertext bytea NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down

DROP TABLE app_secrets;
DROP TABLE inference_settings;
