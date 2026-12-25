-- +goose Up

CREATE TABLE tool_rules (
  server text NOT NULL,
  tool text NOT NULL,
  mode text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (server, tool),
  CONSTRAINT tool_rules_mode_check CHECK (mode IN ('auto', 'manual'))
);

-- +goose Down

DROP TABLE tool_rules;
