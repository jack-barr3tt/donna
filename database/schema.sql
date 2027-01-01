-- Core schema. A server Donna ships that needs tables keeps them in a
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

CREATE TABLE threads (
  id uuid PRIMARY KEY,
  source text NOT NULL,
  transcript_source text,
  captured_at timestamptz NOT NULL,
  captured_tz text NOT NULL,
  metadata jsonb NOT NULL DEFAULT '{}'::jsonb,
  trust text NOT NULL,
  parent_thread_id uuid REFERENCES threads (id),
  status text NOT NULL,
  status_reason text,
  resolved_at timestamptz,
  summary text,
  summary_stage text,
  summary_job_id bigint,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT threads_transcript_source_check CHECK (
    transcript_source IS NULL OR transcript_source = 'device'
  ),
  CONSTRAINT threads_trust_check CHECK (trust IN ('trusted', 'untrusted')),
  CONSTRAINT threads_status_check CHECK (status IN (
    'received',
    'awaiting_transcript',
    'awaiting_attachments',
    'queued',
    'thinking',
    'clarifying',
    'awaiting_approval',
    'executing',
    'paused',
    'actioned',
    'no_action',
    'failed',
    'dismissed'
  )),
  CONSTRAINT threads_summary_stage_check CHECK (
    summary_stage IS NULL OR summary_stage IN ('initial', 'refined')
  )
);

CREATE TRIGGER threads_set_sync_seq
  BEFORE INSERT OR UPDATE ON threads
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX threads_seq_idx ON threads (seq);

CREATE TABLE messages (
  id uuid PRIMARY KEY,
  thread_id uuid NOT NULL REFERENCES threads (id),
  role text NOT NULL DEFAULT 'user',
  body text NOT NULL DEFAULT '',
  created_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT messages_role_check CHECK (role IN ('user', 'agent'))
);

CREATE TRIGGER messages_set_sync_seq
  BEFORE INSERT OR UPDATE ON messages
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX messages_seq_idx ON messages (seq);
CREATE INDEX messages_thread_id_idx ON messages (thread_id);

CREATE TABLE attachments (
  id uuid PRIMARY KEY,
  thread_id uuid NOT NULL REFERENCES threads (id),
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
  expires_at timestamptz,
  revoked_at timestamptz
);

CREATE TABLE inference_settings (
  id boolean PRIMARY KEY DEFAULT true CHECK (id),
  chat_base_url text NOT NULL,
  chat_model text NOT NULL,
  vision boolean NOT NULL,
  embedding_base_url text NOT NULL,
  embedding_model text NOT NULL,
  summary_base_url text NOT NULL,
  summary_model text NOT NULL,
  updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE inference_calls (
  id uuid PRIMARY KEY,
  created_at timestamptz NOT NULL DEFAULT now(),
  kind text NOT NULL,
  purpose text NOT NULL,
  model text NOT NULL DEFAULT '',
  prompt_tokens integer NOT NULL DEFAULT 0,
  completion_tokens integer NOT NULL DEFAULT 0,
  total_tokens integer NOT NULL DEFAULT 0,
  cached_tokens integer NOT NULL DEFAULT 0,
  reasoning_tokens integer NOT NULL DEFAULT 0,
  thread_id uuid,
  memory_id uuid,
  latency_ms integer NOT NULL DEFAULT 0,
  ok boolean NOT NULL,
  error text NOT NULL DEFAULT '',
  CONSTRAINT inference_calls_kind_check CHECK (kind IN ('chat', 'embedding'))
);

CREATE INDEX inference_calls_created_at_idx ON inference_calls (created_at);
CREATE INDEX inference_calls_purpose_idx ON inference_calls (purpose);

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
  own boolean NOT NULL DEFAULT false,
  template text,
  transport text NOT NULL DEFAULT 'streamable-http',
  command text NOT NULL DEFAULT '',
  args jsonb NOT NULL DEFAULT '[]'::jsonb,
  env jsonb NOT NULL DEFAULT '{}'::jsonb,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  CONSTRAINT tool_servers_auth_check CHECK (auth IN ('none', 'bearer', 'oauth')),
  CONSTRAINT tool_servers_trust_check CHECK (trust IN ('trusted', 'untrusted')),
  CONSTRAINT tool_servers_transport_check CHECK (transport IN ('streamable-http', 'sse', 'stdio'))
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

CREATE TABLE agent_runs (
  id uuid PRIMARY KEY,
  thread_id uuid NOT NULL REFERENCES threads (id),
  message_id uuid NOT NULL UNIQUE REFERENCES messages (id),
  round integer NOT NULL,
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
CREATE INDEX agent_runs_thread_id_idx ON agent_runs (thread_id, round);

CREATE TABLE plans (
  id uuid PRIMARY KEY,
  run_id uuid NOT NULL UNIQUE REFERENCES agent_runs (id),
  message_id uuid NOT NULL UNIQUE REFERENCES messages (id),
  thread_id uuid NOT NULL REFERENCES threads (id),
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
CREATE INDEX plans_thread_id_idx ON plans (thread_id);

CREATE TABLE tool_calls (
  id uuid PRIMARY KEY,
  run_id uuid NOT NULL REFERENCES agent_runs (id),
  plan_id uuid NOT NULL REFERENCES plans (id),
  thread_id uuid NOT NULL REFERENCES threads (id),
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
CREATE INDEX tool_calls_thread_id_idx ON tool_calls (thread_id);
CREATE INDEX tool_calls_run_id_idx ON tool_calls (run_id);
CREATE INDEX tool_calls_plan_id_idx ON tool_calls (plan_id);

CREATE TABLE questions (
  id uuid PRIMARY KEY,
  run_id uuid REFERENCES agent_runs (id),
  message_id uuid NOT NULL REFERENCES messages (id),
  thread_id uuid NOT NULL REFERENCES threads (id),
  position integer NOT NULL,
  prompt text NOT NULL,
  kind text NOT NULL,
  options jsonb,
  status text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT questions_kind_check CHECK (
    kind IN ('single_choice', 'multi_choice', 'date', 'datetime', 'confirm', 'free_text')
  ),
  CONSTRAINT questions_status_check CHECK (
    status IN ('open', 'answered', 'skipped', 'superseded')
  )
);

CREATE TRIGGER questions_set_sync_seq
  BEFORE INSERT OR UPDATE ON questions
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX questions_seq_idx ON questions (seq);
CREATE INDEX questions_thread_id_idx ON questions (thread_id);
CREATE INDEX questions_run_id_idx ON questions (run_id);
CREATE INDEX questions_message_id_idx ON questions (message_id);

CREATE TABLE question_answers (
  id uuid PRIMARY KEY,
  question_id uuid NOT NULL REFERENCES questions (id),
  option_ids text[] NOT NULL DEFAULT '{}',
  value text,
  text text,
  skipped boolean NOT NULL DEFAULT false,
  answered_at timestamptz NOT NULL,
  received_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT question_answers_content_check CHECK (
    skipped
    OR cardinality(option_ids) > 0
    OR (value IS NOT NULL AND btrim(value) <> '')
    OR (text IS NOT NULL AND btrim(text) <> '')
  )
);

CREATE TRIGGER question_answers_set_sync_seq
  BEFORE INSERT OR UPDATE ON question_answers
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX question_answers_seq_idx ON question_answers (seq);
CREATE INDEX question_answers_question_id_idx ON question_answers (question_id);

CREATE TABLE followups (
  id uuid PRIMARY KEY,
  parent_thread_id uuid NOT NULL REFERENCES threads (id),
  call_id uuid NOT NULL,
  run_at timestamptz NOT NULL,
  instruction text NOT NULL,
  chain_depth integer NOT NULL,
  status text NOT NULL,
  thread_id uuid REFERENCES threads (id),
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
CREATE INDEX followups_parent_thread_id_idx ON followups (parent_thread_id);
CREATE INDEX followups_thread_id_idx ON followups (thread_id);
CREATE UNIQUE INDEX followups_call_id_live_unique
  ON followups (call_id)
  WHERE deleted_at IS NULL;

CREATE TABLE memories (
  id uuid PRIMARY KEY,
  content text NOT NULL,
  tags text[] NOT NULL DEFAULT '{}',
  source_thread_id uuid,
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
    setweight(to_tsvector('english'::regconfig, coalesce(NEW.content, '')), 'A')
    || setweight(to_tsvector('english'::regconfig, coalesce(array_to_string(NEW.tags, ' '), '')), 'B');
  RETURN NEW;
END;
$$;

CREATE TRIGGER memories_set_search
  BEFORE INSERT OR UPDATE OF content, tags ON memories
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

-- Live thread snapshots: the API LISTENs on donna_thread and rebuilds GET /threads/{id}.
CREATE FUNCTION notify_thread_change() RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  cid uuid;
BEGIN
  IF TG_TABLE_NAME = 'threads' THEN
    cid := COALESCE(NEW.id, OLD.id);
  ELSIF TG_TABLE_NAME = 'question_answers' THEN
    SELECT thread_id INTO cid
    FROM questions
    WHERE id = COALESCE(NEW.question_id, OLD.question_id);
  ELSE
    cid := COALESCE(NEW.thread_id, OLD.thread_id);
  END IF;

  IF cid IS NOT NULL THEN
    PERFORM pg_notify('donna_thread', cid::text);
  END IF;

  RETURN COALESCE(NEW, OLD);
END;
$$;

CREATE TRIGGER threads_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON threads
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER messages_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON messages
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER agent_runs_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON agent_runs
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER plans_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON plans
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER tool_calls_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON tool_calls
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER questions_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON questions
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER question_answers_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON question_answers
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

