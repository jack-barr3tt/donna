-- Core schema (spec §5). A server Donna ships that needs tables keeps them in a
-- Postgres schema named after it. River's tables live in the river schema and
-- are not managed here.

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
    'executing',
    'paused',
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

CREATE TABLE account (
  id uuid PRIMARY KEY,
  password_hash text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX account_one_row ON account ((true));

CREATE TABLE sessions (
  id uuid PRIMARY KEY,
  refresh_token_hash text NOT NULL UNIQUE,
  expires_at timestamptz NOT NULL,
  revoked_at timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz
);

CREATE TABLE devices (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  apns_token text,
  created_at timestamptz NOT NULL DEFAULT now(),
  last_seen_at timestamptz
);

CREATE TABLE robots (
  id uuid PRIMARY KEY,
  name text NOT NULL,
  credential_hash text NOT NULL UNIQUE,
  endpoints text[] NOT NULL DEFAULT '{}',
  created_at timestamptz NOT NULL DEFAULT now(),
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

CREATE TABLE tool_credentials (
  server text NOT NULL,
  name text NOT NULL,
  ciphertext bytea NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (server, name)
);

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

CREATE TABLE tool_rules (
  server text NOT NULL,
  tool text NOT NULL,
  mode text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (server, tool),
  CONSTRAINT tool_rules_mode_check CHECK (mode IN ('auto', 'manual'))
);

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

CREATE TABLE clarifications (
  id uuid PRIMARY KEY,
  run_id uuid REFERENCES agent_runs (id),
  capture_id uuid NOT NULL REFERENCES captures (id),
  position integer NOT NULL,
  prompt text NOT NULL,
  kind text NOT NULL,
  options jsonb,
  status text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT clarifications_kind_check CHECK (
    kind IN ('single_choice', 'multi_choice', 'date', 'datetime', 'confirm', 'free_text')
  ),
  CONSTRAINT clarifications_status_check CHECK (
    status IN ('open', 'answered', 'skipped', 'superseded')
  )
);

CREATE TRIGGER clarifications_set_sync_seq
  BEFORE INSERT OR UPDATE ON clarifications
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX clarifications_seq_idx ON clarifications (seq);
CREATE INDEX clarifications_capture_id_idx ON clarifications (capture_id);
CREATE INDEX clarifications_run_id_idx ON clarifications (run_id);

CREATE TABLE clarification_answers (
  id uuid PRIMARY KEY,
  clarification_id uuid NOT NULL REFERENCES clarifications (id),
  option_ids text[] NOT NULL DEFAULT '{}',
  value text,
  text text,
  skipped boolean NOT NULL DEFAULT false,
  answered_at timestamptz NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT clarification_answers_content_check CHECK (
    skipped
    OR cardinality(option_ids) > 0
    OR (value IS NOT NULL AND btrim(value) <> '')
    OR (text IS NOT NULL AND btrim(text) <> '')
  )
);

CREATE TRIGGER clarification_answers_set_sync_seq
  BEFORE INSERT OR UPDATE ON clarification_answers
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX clarification_answers_seq_idx ON clarification_answers (seq);
CREATE INDEX clarification_answers_clarification_id_idx ON clarification_answers (clarification_id);

CREATE TABLE followups (
  id uuid PRIMARY KEY,
  parent_capture_id uuid NOT NULL REFERENCES captures (id),
  call_id uuid NOT NULL,
  run_at timestamptz NOT NULL,
  instruction text NOT NULL,
  chain_depth integer NOT NULL,
  status text NOT NULL,
  capture_id uuid REFERENCES captures (id),
  job_id bigint,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT followups_status_check CHECK (status IN ('scheduled', 'fired', 'cancelled')),
  CONSTRAINT followups_chain_depth_check CHECK (chain_depth >= 1)
);

CREATE TRIGGER followups_set_sync_seq
  BEFORE INSERT OR UPDATE ON followups
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX followups_seq_idx ON followups (seq);
CREATE INDEX followups_parent_capture_id_idx ON followups (parent_capture_id);
CREATE INDEX followups_capture_id_idx ON followups (capture_id);
CREATE UNIQUE INDEX followups_call_id_live_unique
  ON followups (call_id)
  WHERE deleted_at IS NULL;

CREATE TABLE memories (
  id uuid PRIMARY KEY,
  subject text NOT NULL,
  content text NOT NULL,
  tags text[] NOT NULL DEFAULT '{}',
  pinned boolean NOT NULL DEFAULT false,
  confirmed boolean NOT NULL DEFAULT false,
  source_capture_id uuid,
  embedding vector(768),
  embedding_model text,
  search tsvector NOT NULL,
  last_used_at timestamptz,
  use_count integer NOT NULL DEFAULT 0,
  client_time timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz
);

CREATE FUNCTION memories_set_search() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  NEW.search :=
    setweight(to_tsvector('english'::regconfig, coalesce(NEW.subject, '')), 'A')
    || setweight(to_tsvector('english'::regconfig, coalesce(NEW.content, '')), 'B')
    || setweight(to_tsvector('english'::regconfig, coalesce(array_to_string(NEW.tags, ' '), '')), 'C');
  RETURN NEW;
END;
$$;

CREATE TRIGGER memories_set_search
  BEFORE INSERT OR UPDATE OF subject, content, tags ON memories
  FOR EACH ROW
  EXECUTE FUNCTION memories_set_search();

CREATE TRIGGER memories_set_sync_seq
  BEFORE INSERT OR UPDATE ON memories
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX memories_seq_idx ON memories (seq);
CREATE INDEX memories_search_idx ON memories USING gin (search);
CREATE INDEX memories_embedding_hnsw_idx
  ON memories USING hnsw (embedding vector_cosine_ops)
  WHERE embedding IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE memory_links (
  id uuid PRIMARY KEY,
  from_id uuid NOT NULL REFERENCES memories (id),
  to_id uuid NOT NULL REFERENCES memories (id),
  relation text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT memory_links_distinct_check CHECK (from_id <> to_id)
);

CREATE UNIQUE INDEX memory_links_live_unique
  ON memory_links (from_id, to_id, relation)
  WHERE deleted_at IS NULL;

CREATE TRIGGER memory_links_set_sync_seq
  BEFORE INSERT OR UPDATE ON memory_links
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX memory_links_seq_idx ON memory_links (seq);
CREATE INDEX memory_links_from_id_idx ON memory_links (from_id);
CREATE INDEX memory_links_to_id_idx ON memory_links (to_id);
