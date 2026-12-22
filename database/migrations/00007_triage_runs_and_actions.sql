-- +goose Up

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

-- +goose Down

DROP TABLE actions;
DROP TABLE triage_runs;
