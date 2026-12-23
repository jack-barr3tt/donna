-- +goose Up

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

-- +goose StatementBegin
DO $$
DECLARE
  cap record;
  note text;
  note_index integer;
  latest_run uuid;
  question_id uuid;
  next_position integer;
BEGIN
  FOR cap IN
    SELECT id, metadata
    FROM captures
    WHERE metadata ? 'notes' AND jsonb_typeof(metadata->'notes') = 'array'
  LOOP
    SELECT id INTO latest_run
    FROM agent_runs
    WHERE capture_id = cap.id AND deleted_at IS NULL
    ORDER BY round DESC, created_at DESC
    LIMIT 1;

    SELECT COALESCE(MAX(position), -1) + 1 INTO next_position
    FROM clarifications
    WHERE capture_id = cap.id AND run_id IS NOT DISTINCT FROM latest_run;

    note_index := 0;
    FOR note IN
      SELECT jsonb_array_elements_text(cap.metadata->'notes')
    LOOP
      IF btrim(note) = '' THEN
        CONTINUE;
      END IF;

      question_id := gen_random_uuid();
      INSERT INTO clarifications (
        id, run_id, capture_id, position, prompt, kind, options, status
      ) VALUES (
        question_id, latest_run, cap.id, next_position + note_index,
        'Requeue note', 'free_text', NULL, 'answered'
      );
      INSERT INTO clarification_answers (
        id, clarification_id, option_ids, text, skipped, answered_at
      ) VALUES (
        gen_random_uuid(), question_id, '{}', note, false, now()
      );
      note_index := note_index + 1;
    END LOOP;
  END LOOP;
END;
$$;
-- +goose StatementEnd

UPDATE captures
SET metadata = metadata - 'notes', updated_at = now()
WHERE metadata ? 'notes';

-- +goose Down

UPDATE captures c
SET metadata = jsonb_set(
  COALESCE(c.metadata, '{}'::jsonb),
  '{notes}',
  COALESCE((
    SELECT jsonb_agg(a.text ORDER BY q.created_at, q.position)
    FROM clarifications q
    JOIN clarification_answers a ON a.clarification_id = q.id
    WHERE q.capture_id = c.id
      AND q.prompt = 'Requeue note'
      AND q.kind = 'free_text'
      AND a.text IS NOT NULL
      AND q.deleted_at IS NULL
      AND a.deleted_at IS NULL
  ), '[]'::jsonb),
  true
)
WHERE EXISTS (
  SELECT 1 FROM clarifications q
  WHERE q.capture_id = c.id AND q.prompt = 'Requeue note'
);

DROP TABLE clarification_answers;
DROP TABLE clarifications;
