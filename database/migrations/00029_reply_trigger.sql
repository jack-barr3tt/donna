-- +goose Up

ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_trigger_check;

UPDATE agent_runs SET trigger = 'reply' WHERE trigger = 'requeue';

ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_trigger_check CHECK (
  trigger IN ('thread', 'answer', 'plan_finished', 'reply', 'undo', 'retry', 'followup')
);

UPDATE clarifications SET prompt = 'Reply' WHERE prompt = 'Requeue note';

-- +goose Down

ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_trigger_check;

UPDATE agent_runs SET trigger = 'requeue' WHERE trigger = 'reply';

ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_trigger_check CHECK (
  trigger IN ('thread', 'answer', 'plan_finished', 'requeue', 'undo', 'retry', 'followup')
);

UPDATE clarifications SET prompt = 'Requeue note' WHERE prompt = 'Reply';
