-- +goose Up

INSERT INTO plans (id, run_id, capture_id, summary, status)
SELECT gen_random_uuid(), r.id, r.capture_id, COALESCE(NULLIF(r.summary, ''), 'Calls'), 'finished'
FROM agent_runs r
WHERE EXISTS (
  SELECT 1 FROM tool_calls c WHERE c.run_id = r.id AND c.plan_id IS NULL
)
AND NOT EXISTS (
  SELECT 1 FROM plans p WHERE p.run_id = r.id
);

UPDATE tool_calls c
SET plan_id = p.id
FROM plans p
WHERE c.run_id = p.run_id AND c.plan_id IS NULL;

ALTER TABLE tool_calls ALTER COLUMN plan_id SET NOT NULL;

-- +goose Down

ALTER TABLE tool_calls ALTER COLUMN plan_id DROP NOT NULL;
