-- +goose Up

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

INSERT INTO messages (id, thread_id, role, body, created_at, seq)
SELECT gen_random_uuid(), id, 'user', body, created_at, nextval('sync_seq')
FROM threads;

INSERT INTO messages (id, thread_id, role, body, created_at, seq)
SELECT q.id, q.thread_id, 'user', COALESCE(a.text, ''), q.created_at, nextval('sync_seq')
FROM questions q
LEFT JOIN LATERAL (
  SELECT text
  FROM question_answers
  WHERE question_id = q.id AND deleted_at IS NULL
  ORDER BY answered_at DESC
  LIMIT 1
) a ON true
WHERE q.prompt = 'Reply' AND q.deleted_at IS NULL;

DELETE FROM question_answers
WHERE question_id IN (SELECT id FROM questions WHERE prompt = 'Reply');

DELETE FROM questions
WHERE prompt = 'Reply';

INSERT INTO messages (id, thread_id, role, body, created_at, seq)
SELECT q.id, q.thread_id, 'user', COALESCE(a.text, ''), q.created_at, nextval('sync_seq')
FROM questions q
LEFT JOIN LATERAL (
  SELECT text
  FROM question_answers
  WHERE question_id = q.id AND deleted_at IS NULL
  ORDER BY answered_at DESC
  LIMIT 1
) a ON true
WHERE q.run_id IS NULL AND q.deleted_at IS NULL
  AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.id = q.id);

DELETE FROM question_answers
WHERE question_id IN (SELECT id FROM questions WHERE run_id IS NULL);

DELETE FROM questions
WHERE run_id IS NULL;

CREATE TEMP TABLE run_messages (
  run_id uuid PRIMARY KEY,
  message_id uuid NOT NULL
);

INSERT INTO run_messages (run_id, message_id)
SELECT id, gen_random_uuid()
FROM agent_runs;

INSERT INTO messages (id, thread_id, role, body, created_at, seq)
SELECT rm.message_id, r.thread_id, 'agent', COALESCE(r.summary, ''), r.created_at, nextval('sync_seq')
FROM run_messages rm
JOIN agent_runs r ON r.id = rm.run_id;

ALTER TABLE agent_runs
  ADD COLUMN message_id uuid REFERENCES messages (id);

UPDATE agent_runs r
SET message_id = rm.message_id
FROM run_messages rm
WHERE r.id = rm.run_id;

ALTER TABLE agent_runs
  ALTER COLUMN message_id SET NOT NULL;

ALTER TABLE agent_runs
  ADD CONSTRAINT agent_runs_message_id_key UNIQUE (message_id);

ALTER TABLE questions
  ADD COLUMN message_id uuid REFERENCES messages (id);

UPDATE questions q
SET message_id = r.message_id
FROM agent_runs r
WHERE q.run_id = r.id;

ALTER TABLE questions
  ALTER COLUMN message_id SET NOT NULL;

CREATE INDEX questions_message_id_idx ON questions (message_id);

ALTER TABLE plans
  ADD COLUMN message_id uuid REFERENCES messages (id);

UPDATE plans p
SET message_id = r.message_id
FROM agent_runs r
WHERE p.run_id = r.id;

ALTER TABLE plans
  ALTER COLUMN message_id SET NOT NULL;

ALTER TABLE plans
  ADD CONSTRAINT plans_message_id_key UNIQUE (message_id);

INSERT INTO messages (id, thread_id, role, body, created_at, seq)
SELECT gen_random_uuid(), t.id, 'user', t.body, t.created_at, nextval('sync_seq')
FROM threads t
WHERE NOT EXISTS (
  SELECT 1 FROM messages m
  WHERE m.thread_id = t.id AND m.role = 'user' AND m.deleted_at IS NULL
);

ALTER TABLE threads
  DROP COLUMN body;

DROP TABLE run_messages;

CREATE TRIGGER messages_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON messages
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

-- +goose Down

DROP TRIGGER IF EXISTS messages_notify_change ON messages;

ALTER TABLE threads
  ADD COLUMN body text NOT NULL DEFAULT '';

UPDATE threads t
SET body = COALESCE((
  SELECT m.body
  FROM messages m
  WHERE m.thread_id = t.id AND m.role = 'user' AND m.deleted_at IS NULL
  ORDER BY m.created_at ASC, m.seq ASC
  LIMIT 1
), '');

ALTER TABLE plans
  DROP CONSTRAINT IF EXISTS plans_message_id_key;

ALTER TABLE plans
  DROP COLUMN message_id;

DROP INDEX IF EXISTS questions_message_id_idx;

ALTER TABLE questions
  DROP COLUMN message_id;

ALTER TABLE agent_runs
  DROP CONSTRAINT IF EXISTS agent_runs_message_id_key;

ALTER TABLE agent_runs
  DROP COLUMN message_id;

DROP TRIGGER IF EXISTS messages_set_sync_seq ON messages;
DROP TABLE messages;
