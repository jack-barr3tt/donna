-- Core schema (spec §5). Integration tables live in backend/integrations/<name>/schema.sql
-- and are applied through matching files in database/migrations/. River's tables live in the
-- river schema and are not managed here.

CREATE EXTENSION IF NOT EXISTS vector;

CREATE SEQUENCE sync_seq;

CREATE FUNCTION set_sync_seq() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  NEW.seq := nextval('sync_seq');
  RETURN NEW;
END;
$$;

CREATE TABLE captures (
  id uuid PRIMARY KEY,
  source text NOT NULL,
  body text NOT NULL DEFAULT '',
  transcript_source text,
  captured_at timestamptz NOT NULL,
  captured_tz text NOT NULL,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  trust text NOT NULL,
  parent_capture_id uuid REFERENCES captures (id),
  status text NOT NULL,
  status_reason text,
  resolved_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT captures_transcript_source_check CHECK (
    transcript_source IS NULL OR transcript_source = 'device'
  ),
  CONSTRAINT captures_trust_check CHECK (trust IN ('trusted', 'untrusted')),
  CONSTRAINT captures_status_check CHECK (status IN (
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
  ))
);

CREATE TRIGGER captures_set_sync_seq
  BEFORE INSERT OR UPDATE ON captures
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX captures_seq_idx ON captures (seq);

CREATE TABLE attachments (
  id uuid PRIMARY KEY,
  capture_id uuid NOT NULL REFERENCES captures (id),
  kind text NOT NULL,
  content_type text NOT NULL,
  bytes bigint,
  sha256 text,
  width integer,
  height integer,
  storage_path text,
  uploaded_at timestamptz,
  purged_at timestamptz,
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT attachments_kind_check CHECK (kind IN ('audio', 'image', 'file'))
);

CREATE TRIGGER attachments_set_sync_seq
  BEFORE INSERT OR UPDATE ON attachments
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX attachments_seq_idx ON attachments (seq);

CREATE TABLE applied_ops (
  op_id uuid PRIMARY KEY,
  type text NOT NULL,
  applied_at timestamptz NOT NULL DEFAULT now(),
  result jsonb NOT NULL
);

CREATE TABLE devices (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  api_key_hash text NOT NULL UNIQUE,
  apns_token text,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz,
  revoked_at timestamptz
);

CREATE TABLE inference_settings (
  id boolean PRIMARY KEY DEFAULT true CHECK (id),
  chat_base_url text NOT NULL,
  chat_model text NOT NULL,
  vision boolean NOT NULL,
  embedding_base_url text NOT NULL,
  embedding_model text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE app_secrets (
  name text PRIMARY KEY,
  ciphertext bytea NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE integration_credentials (
  integration text NOT NULL,
  name text NOT NULL,
  ciphertext bytea NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (integration, name)
);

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
