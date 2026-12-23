-- +goose Up

DROP TABLE actions;
DROP TABLE triage_runs;

ALTER TABLE captures DROP CONSTRAINT captures_status_check;
ALTER TABLE captures ADD CONSTRAINT captures_status_check CHECK (status IN (
  'received',
  'awaiting_transcript',
  'awaiting_attachments',
  'queued',
  'triaging',
  'clarifying',
  'awaiting_approval',
  'executing',
  'paused',
  'actioned',
  'no_action',
  'failed',
  'dismissed'
));

UPDATE captures
SET status = 'queued', status_reason = NULL, updated_at = now()
WHERE status IN ('awaiting_approval', 'triaging') AND deleted_at IS NULL;

ALTER TABLE integration_credentials RENAME TO tool_credentials;
ALTER TABLE tool_credentials RENAME COLUMN integration TO server;

CREATE TABLE agent_runs (
  id uuid PRIMARY KEY,
  capture_id uuid NOT NULL REFERENCES captures (id),
  round integer NOT NULL,
  trigger text NOT NULL,
  undo_call_id uuid,
  model text,
  prompt_name text,
  prompt_version text,
  steps jsonb NOT NULL DEFAULT '[]'::jsonb,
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
    trigger IN ('capture', 'answer', 'plan_finished', 'requeue', 'undo', 'retry', 'followup')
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
CREATE INDEX agent_runs_capture_id_idx ON agent_runs (capture_id, round);

CREATE TABLE plans (
  id uuid PRIMARY KEY,
  run_id uuid NOT NULL UNIQUE REFERENCES agent_runs (id),
  capture_id uuid NOT NULL REFERENCES captures (id),
  summary text NOT NULL,
  status text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT plans_status_check CHECK (
    status IN ('awaiting_approval', 'executing', 'finished', 'cancelled')
  )
);

CREATE TRIGGER plans_set_sync_seq
  BEFORE INSERT OR UPDATE ON plans
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX plans_seq_idx ON plans (seq);
CREATE INDEX plans_capture_id_idx ON plans (capture_id);

CREATE TABLE tool_calls (
  id uuid PRIMARY KEY,
  plan_id uuid NOT NULL REFERENCES plans (id),
  capture_id uuid NOT NULL REFERENCES captures (id),
  position integer NOT NULL,
  server text NOT NULL,
  tool text NOT NULL,
  arguments jsonb NOT NULL,
  summary text NOT NULL,
  status text NOT NULL,
  decided_by text,
  reject_reason text,
  result text,
  error text,
  decided_at timestamptz,
  executed_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT tool_calls_status_check CHECK (
    status IN (
      'proposed',
      'approved',
      'rejected',
      'cancelled',
      'executing',
      'done',
      'failed',
      'unknown'
    )
  ),
  CONSTRAINT tool_calls_decided_by_check CHECK (
    decided_by IS NULL OR decided_by IN ('user', 'rule')
  )
);

CREATE TRIGGER tool_calls_set_sync_seq
  BEFORE INSERT OR UPDATE ON tool_calls
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX tool_calls_seq_idx ON tool_calls (seq);
CREATE INDEX tool_calls_capture_id_idx ON tool_calls (capture_id);
CREATE INDEX tool_calls_plan_id_idx ON tool_calls (plan_id);

-- +goose Down

DROP TABLE tool_calls;
DROP TABLE plans;
DROP TABLE agent_runs;

ALTER TABLE tool_credentials RENAME COLUMN server TO integration;
ALTER TABLE tool_credentials RENAME TO integration_credentials;

UPDATE captures
SET status = 'queued', status_reason = NULL, updated_at = now()
WHERE status IN ('executing', 'paused') AND deleted_at IS NULL;

ALTER TABLE captures DROP CONSTRAINT captures_status_check;
ALTER TABLE captures ADD CONSTRAINT captures_status_check CHECK (status IN (
  'received',
  'awaiting_transcript',
  'awaiting_attachments',
  'queued',
  'triaging',
  'clarifying',
  'awaiting_approval',
  'actioned',
  'no_action',
  'failed',
  'dismissed'
));

CREATE TABLE triage_runs (
  id uuid PRIMARY KEY,
  capture_id uuid NOT NULL REFERENCES captures (id),
  round integer NOT NULL,
  trigger text NOT NULL,
  model text,
  prompt_name text,
  prompt_version text,
  context jsonb,
  passes jsonb NOT NULL DEFAULT '[]'::jsonb,
  raw_output text,
  plan jsonb,
  validation_errors jsonb,
  outcome text,
  latency_ms integer,
  trace_id text,
  created_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT triage_runs_trigger_check CHECK (
    trigger IN ('capture', 'answer', 'rejection', 'retry', 'manual', 'scheduled')
  ),
  CONSTRAINT triage_runs_outcome_check CHECK (
    outcome IS NULL OR outcome IN (
      'executed',
      'awaiting_approval',
      'clarifying',
      'invalid',
      'no_action'
    )
  )
);

CREATE TRIGGER triage_runs_set_sync_seq
  BEFORE INSERT OR UPDATE ON triage_runs
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX triage_runs_seq_idx ON triage_runs (seq);
CREATE INDEX triage_runs_capture_id_idx ON triage_runs (capture_id, round);

CREATE TABLE actions (
  id uuid PRIMARY KEY,
  triage_run_id uuid NOT NULL REFERENCES triage_runs (id),
  capture_id uuid NOT NULL REFERENCES captures (id),
  type text NOT NULL,
  params jsonb NOT NULL,
  depends_on uuid[] NOT NULL DEFAULT '{}',
  display jsonb NOT NULL,
  rationale text NOT NULL,
  confidence numeric NOT NULL,
  approval_mode text NOT NULL,
  status text NOT NULL,
  external_ref jsonb,
  undo jsonb,
  error text,
  executed_at timestamptz,
  undone_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT actions_approval_mode_check CHECK (
    approval_mode IN ('auto', 'manual', 'blocking')
  ),
  CONSTRAINT actions_status_check CHECK (
    status IN (
      'proposed',
      'approved',
      'rejected',
      'cancelled',
      'executing',
      'done',
      'failed',
      'undone'
    )
  )
);

CREATE TRIGGER actions_set_sync_seq
  BEFORE INSERT OR UPDATE ON actions
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX actions_seq_idx ON actions (seq);
CREATE INDEX actions_capture_id_idx ON actions (capture_id);
CREATE INDEX actions_triage_run_id_idx ON actions (triage_run_id);
