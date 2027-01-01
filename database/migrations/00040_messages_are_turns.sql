-- +goose Up

ALTER TABLE messages
  ADD COLUMN trigger text,
  ADD COLUMN model text,
  ADD COLUMN prompt_name text,
  ADD COLUMN prompt_version text,
  ADD COLUMN tainted boolean NOT NULL DEFAULT false,
  ADD COLUMN raw_output text,
  ADD COLUMN outcome text,
  ADD COLUMN validation_errors jsonb,
  ADD COLUMN latency_ms integer;

UPDATE messages m
SET
  trigger = r.trigger,
  model = r.model,
  prompt_name = r.prompt_name,
  prompt_version = r.prompt_version,
  tainted = r.tainted,
  raw_output = r.raw_output,
  outcome = r.outcome,
  validation_errors = r.validation_errors,
  latency_ms = r.latency_ms,
  body = CASE WHEN m.body = '' THEN COALESCE(r.summary, '') ELSE m.body END
FROM agent_runs r
WHERE r.message_id = m.id;

UPDATE messages
SET trigger = 'reply'
WHERE role = 'agent' AND trigger = 'undo';

ALTER TABLE messages
  ADD CONSTRAINT messages_trigger_check CHECK (
    trigger IS NULL OR trigger IN ('thread', 'answer', 'plan_finished', 'reply', 'retry', 'followup')
  ),
  ADD CONSTRAINT messages_outcome_check CHECK (
    outcome IS NULL OR outcome IN ('plan', 'questions', 'done', 'invalid')
  ),
  ADD CONSTRAINT messages_agent_trigger_check CHECK (
    (role = 'user' AND trigger IS NULL AND outcome IS NULL)
    OR (role = 'agent' AND trigger IS NOT NULL)
  );

CREATE INDEX messages_thread_agent_idx ON messages (thread_id, created_at)
  WHERE role = 'agent' AND deleted_at IS NULL;

ALTER TABLE plans DROP CONSTRAINT plans_run_id_fkey;
ALTER TABLE plans DROP CONSTRAINT plans_run_id_key;
ALTER TABLE plans DROP COLUMN run_id;

DROP INDEX IF EXISTS tool_calls_run_id_idx;
ALTER TABLE tool_calls DROP CONSTRAINT tool_calls_run_id_fkey;
ALTER TABLE tool_calls DROP COLUMN run_id;

DROP INDEX IF EXISTS questions_run_id_idx;
ALTER TABLE questions DROP CONSTRAINT questions_run_id_fkey;
ALTER TABLE questions DROP COLUMN run_id;

ALTER TABLE attachments
  ADD COLUMN message_id uuid REFERENCES messages (id);

UPDATE attachments a
SET message_id = (
  SELECT m.id
  FROM messages m
  WHERE m.thread_id = a.thread_id AND m.role = 'user' AND m.deleted_at IS NULL
  ORDER BY m.created_at ASC, m.seq ASC
  LIMIT 1
);

ALTER TABLE attachments
  ALTER COLUMN message_id SET NOT NULL;

CREATE INDEX attachments_message_id_idx ON attachments (message_id);

DROP TRIGGER IF EXISTS agent_runs_notify_change ON agent_runs;
DROP TRIGGER IF EXISTS agent_runs_set_sync_seq ON agent_runs;
DROP TABLE agent_runs;

-- +goose Down

CREATE TABLE agent_runs (
  id uuid PRIMARY KEY,
  thread_id uuid NOT NULL REFERENCES threads (id),
  message_id uuid NOT NULL UNIQUE REFERENCES messages (id),
  trigger text NOT NULL,
  model text,
  prompt_name text,
  prompt_version text,
  tainted boolean NOT NULL DEFAULT false,
  raw_output text,
  outcome text,
  summary text,
  validation_errors jsonb,
  latency_ms integer,
  trace_id text,
  created_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT agent_runs_trigger_check CHECK (
    trigger IN ('thread', 'answer', 'plan_finished', 'reply', 'undo', 'retry', 'followup')
  ),
  CONSTRAINT agent_runs_outcome_check CHECK (
    outcome IS NULL OR outcome IN ('plan', 'questions', 'done', 'invalid')
  )
);

CREATE TRIGGER agent_runs_set_sync_seq
  BEFORE INSERT OR UPDATE ON agent_runs
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX agent_runs_seq_idx ON agent_runs (seq);
CREATE INDEX agent_runs_thread_id_idx ON agent_runs (thread_id, created_at);

INSERT INTO agent_runs (
  id, thread_id, message_id, trigger, model, prompt_name, prompt_version,
  tainted, raw_output, outcome, summary, validation_errors, latency_ms,
  created_at, seq, deleted_at
)
SELECT
  gen_random_uuid(), thread_id, id, trigger, model, prompt_name, prompt_version,
  tainted, raw_output, outcome, NULLIF(body, ''), validation_errors, latency_ms,
  created_at, nextval('sync_seq'), deleted_at
FROM messages
WHERE role = 'agent';

CREATE TRIGGER agent_runs_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON agent_runs
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

ALTER TABLE plans
  ADD COLUMN run_id uuid REFERENCES agent_runs (id);

UPDATE plans p
SET run_id = r.id
FROM agent_runs r
WHERE r.message_id = p.message_id;

ALTER TABLE plans
  ALTER COLUMN run_id SET NOT NULL;

ALTER TABLE plans
  ADD CONSTRAINT plans_run_id_key UNIQUE (run_id);

ALTER TABLE tool_calls
  ADD COLUMN run_id uuid REFERENCES agent_runs (id);

UPDATE tool_calls c
SET run_id = p.run_id
FROM plans p
WHERE p.id = c.plan_id;

ALTER TABLE tool_calls
  ALTER COLUMN run_id SET NOT NULL;

CREATE INDEX tool_calls_run_id_idx ON tool_calls (run_id);

ALTER TABLE questions
  ADD COLUMN run_id uuid REFERENCES agent_runs (id);

UPDATE questions q
SET run_id = r.id
FROM agent_runs r
WHERE r.message_id = q.message_id;

CREATE INDEX questions_run_id_idx ON questions (run_id);

DROP INDEX IF EXISTS attachments_message_id_idx;
ALTER TABLE attachments DROP COLUMN message_id;

DROP INDEX IF EXISTS messages_thread_agent_idx;
ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_agent_trigger_check;
ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_outcome_check;
ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_trigger_check;
ALTER TABLE messages
  DROP COLUMN trigger,
  DROP COLUMN model,
  DROP COLUMN prompt_name,
  DROP COLUMN prompt_version,
  DROP COLUMN tainted,
  DROP COLUMN raw_output,
  DROP COLUMN outcome,
  DROP COLUMN validation_errors,
  DROP COLUMN latency_ms;
