-- +goose Up

DROP INDEX IF EXISTS agent_runs_thread_id_idx;
ALTER TABLE agent_runs DROP COLUMN round;
CREATE INDEX agent_runs_thread_id_idx ON agent_runs (thread_id, created_at);

-- +goose Down

DROP INDEX IF EXISTS agent_runs_thread_id_idx;
ALTER TABLE agent_runs ADD COLUMN round integer;
UPDATE agent_runs AS run
SET round = numbered.n
FROM (
  SELECT id, ROW_NUMBER() OVER (PARTITION BY thread_id ORDER BY created_at, id) AS n
  FROM agent_runs
) AS numbered
WHERE run.id = numbered.id;
ALTER TABLE agent_runs ALTER COLUMN round SET NOT NULL;
CREATE INDEX agent_runs_thread_id_idx ON agent_runs (thread_id, round);
