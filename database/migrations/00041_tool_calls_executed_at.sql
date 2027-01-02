-- +goose Up

CREATE INDEX tool_calls_executed_at_idx ON tool_calls (executed_at)
  WHERE executed_at IS NOT NULL;

-- +goose Down

DROP INDEX tool_calls_executed_at_idx;
