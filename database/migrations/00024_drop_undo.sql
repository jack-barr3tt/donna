-- +goose Up

ALTER TABLE agent_runs DROP COLUMN undo_call_id;

-- +goose Down

ALTER TABLE agent_runs ADD COLUMN undo_call_id uuid;
