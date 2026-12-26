-- +goose Up

UPDATE tool_server_tools AS tools
SET approval = rules.mode
FROM tool_rules AS rules
WHERE tools.server = rules.server
  AND tools.tool = rules.tool;

DELETE FROM tool_rules
WHERE server IN (SELECT name FROM tool_servers);

-- +goose Down

-- External approval stays on tool_server_tools. The previous override rows are not restored.
