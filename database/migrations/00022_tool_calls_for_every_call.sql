-- +goose Up

ALTER TABLE tool_calls ADD COLUMN run_id uuid REFERENCES agent_runs (id);

UPDATE tool_calls c
SET run_id = p.run_id
FROM plans p
WHERE c.plan_id = p.id;

ALTER TABLE tool_calls ALTER COLUMN plan_id DROP NOT NULL;

-- +goose StatementBegin
DO $$
DECLARE
  run RECORD;
  turn jsonb;
  call jsonb;
  pos integer;
  call_status text;
  call_result text;
  call_error text;
BEGIN
  FOR run IN SELECT id, capture_id, steps, created_at FROM agent_runs LOOP
    pos := 0;
    FOR turn IN SELECT value FROM jsonb_array_elements(COALESCE(run.steps, '[]'::jsonb)) LOOP
      FOR call IN SELECT value FROM jsonb_array_elements(COALESCE(turn->'calls', '[]'::jsonb)) LOOP
        call_error := NULLIF(call->>'error', '');
        call_result := NULLIF(call->>'result', '');
        call_status := 'done';
        IF call_error IS NOT NULL THEN
          call_status := 'failed';
        END IF;

        INSERT INTO tool_calls (
          id, run_id, plan_id, capture_id, position, server, tool, arguments, summary, status, result, error, executed_at
        ) VALUES (
          gen_random_uuid(),
          run.id,
          NULL,
          run.capture_id,
          pos,
          call->>'server',
          call->>'tool',
          COALESCE(call->'arguments', '{}'::jsonb),
          (call->>'server') || '.' || (call->>'tool'),
          call_status,
          call_result,
          call_error,
          run.created_at
        );
        pos := pos + 1;
      END LOOP;
    END LOOP;

    UPDATE tool_calls
    SET position = position + pos
    WHERE run_id = run.id AND plan_id IS NOT NULL;
  END LOOP;
END $$;
-- +goose StatementEnd

ALTER TABLE tool_calls ALTER COLUMN run_id SET NOT NULL;
CREATE INDEX tool_calls_run_id_idx ON tool_calls (run_id);
ALTER TABLE agent_runs DROP COLUMN steps;

-- +goose Down

ALTER TABLE agent_runs ADD COLUMN steps jsonb NOT NULL DEFAULT '[]'::jsonb;

UPDATE agent_runs r
SET steps = COALESCE((
  SELECT jsonb_build_array(jsonb_build_object(
    'calls', jsonb_agg(jsonb_build_object(
      'server', c.server,
      'tool', c.tool,
      'arguments', c.arguments,
      'result', COALESCE(c.result, ''),
      'error', COALESCE(c.error, '')
    ) ORDER BY c.position)
  ))
  FROM tool_calls c
  WHERE c.run_id = r.id AND c.plan_id IS NULL AND c.deleted_at IS NULL
), '[]'::jsonb);

DELETE FROM tool_calls WHERE plan_id IS NULL;

DROP INDEX tool_calls_run_id_idx;
ALTER TABLE tool_calls DROP COLUMN run_id;
ALTER TABLE tool_calls ALTER COLUMN plan_id SET NOT NULL;
