-- +goose Up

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

-- +goose Down

DROP TABLE inference_calls;
