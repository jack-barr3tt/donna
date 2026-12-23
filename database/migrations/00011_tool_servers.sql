-- +goose Up

CREATE TABLE tool_servers (
  name text PRIMARY KEY,
  url text NOT NULL,
  auth text NOT NULL,
  trust text NOT NULL,
  note text NOT NULL DEFAULT '',
  enabled boolean NOT NULL DEFAULT true,
  template text,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT tool_servers_auth_check CHECK (auth IN ('none', 'bearer', 'oauth')),
  CONSTRAINT tool_servers_trust_check CHECK (trust IN ('trusted', 'untrusted'))
);

CREATE TABLE tool_server_tools (
  server text NOT NULL REFERENCES tool_servers (name) ON DELETE CASCADE,
  tool text NOT NULL,
  access text NOT NULL,
  approval text NOT NULL,
  enabled boolean NOT NULL DEFAULT false,
  PRIMARY KEY (server, tool),
  CONSTRAINT tool_server_tools_access_check CHECK (access IN ('pure', 'impure')),
  CONSTRAINT tool_server_tools_approval_check CHECK (approval IN ('auto', 'manual'))
);

-- +goose Down

DROP TABLE tool_server_tools;
DROP TABLE tool_servers;
