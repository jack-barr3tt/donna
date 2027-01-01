-- +goose Up

ALTER TABLE tool_servers
  ADD COLUMN transport text NOT NULL DEFAULT 'streamable-http',
  ADD COLUMN command text NOT NULL DEFAULT '',
  ADD COLUMN args jsonb NOT NULL DEFAULT '[]'::jsonb,
  ADD COLUMN env jsonb NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE tool_servers
  ADD CONSTRAINT tool_servers_transport_check CHECK (transport IN ('streamable-http', 'sse', 'stdio'));

-- +goose Down

ALTER TABLE tool_servers
  DROP CONSTRAINT tool_servers_transport_check;

ALTER TABLE tool_servers
  DROP COLUMN transport,
  DROP COLUMN command,
  DROP COLUMN args,
  DROP COLUMN env;
