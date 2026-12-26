-- +goose Up

ALTER TABLE tool_servers ADD COLUMN own boolean NOT NULL DEFAULT false;

INSERT INTO tool_servers (name, url, auth, trust, note, enabled, own, created_at, updated_at)
VALUES
  ('memory', 'http://127.0.0.1:8092/mcp', 'none', 'trusted', 'Facts Donna keeps about the user. Search before asking who someone is. Update an existing memory rather than creating a duplicate. memory_create returns close matches instead of inserting; set force only when the fact is different.', true, true, now(), now()),
  ('js', 'http://127.0.0.1:8091/mcp', 'none', 'trusted', 'Sandboxed JavaScript for computation such as dates, formatting and data handling. Scripts cannot change anything outside the sandbox. Call packages, then import from those packages in run. Put any values the script needs in the script.', true, true, now(), now()),
  ('followups', 'http://127.0.0.1:8093/mcp', 'none', 'trusted', 'Schedule Donna to check back later. Use at for a clock time, or after for a delay such as P2D or PT4H. The instruction says what to check and decide.', true, true, now(), now());

INSERT INTO tool_server_tools (server, tool, access, approval, enabled)
VALUES
  ('memory', 'memory_search', 'pure', 'auto', true),
  ('memory', 'memory_create', 'impure', 'auto', true),
  ('memory', 'memory_update', 'impure', 'auto', true),
  ('memory', 'memory_link', 'impure', 'auto', true),
  ('memory', 'memory_unlink', 'impure', 'auto', true),
  ('memory', 'memory_delete', 'impure', 'manual', true),
  ('js', 'packages', 'pure', 'auto', true),
  ('js', 'run', 'pure', 'auto', true),
  ('followups', 'followup_schedule', 'impure', 'auto', true);

UPDATE tool_server_tools AS tools
SET approval = rules.mode
FROM tool_rules AS rules
WHERE tools.server = rules.server
  AND tools.tool = rules.tool;

DROP TABLE tool_rules;

-- +goose Down

CREATE TABLE tool_rules (
  server text NOT NULL,
  tool text NOT NULL,
  mode text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (server, tool),
  CONSTRAINT tool_rules_mode_check CHECK (mode IN ('auto', 'manual'))
);

INSERT INTO tool_rules (server, tool, mode, updated_at)
SELECT server, tool, approval, now()
FROM tool_server_tools
WHERE server IN (SELECT name FROM tool_servers WHERE own);

DELETE FROM tool_servers WHERE own;

ALTER TABLE tool_servers DROP COLUMN own;
