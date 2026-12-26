-- +goose Up

ALTER TABLE tool_servers DROP COLUMN enabled;

-- +goose Down

ALTER TABLE tool_servers ADD COLUMN enabled boolean NOT NULL DEFAULT true;
