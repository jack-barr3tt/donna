-- +goose Up

ALTER TABLE inference_settings
  ADD COLUMN summary_base_url text,
  ADD COLUMN summary_model text;

UPDATE inference_settings
SET
  summary_base_url = chat_base_url,
  summary_model = chat_model;

ALTER TABLE inference_settings
  ALTER COLUMN summary_base_url SET NOT NULL,
  ALTER COLUMN summary_model SET NOT NULL;

INSERT INTO app_secrets (name, ciphertext, updated_at)
SELECT 'summary_api_key', ciphertext, now()
FROM app_secrets
WHERE name = 'chat_api_key'
ON CONFLICT (name) DO NOTHING;

-- +goose Down

DELETE FROM app_secrets WHERE name = 'summary_api_key';

ALTER TABLE inference_settings
  DROP COLUMN summary_base_url,
  DROP COLUMN summary_model;
