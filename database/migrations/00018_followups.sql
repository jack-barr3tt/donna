-- +goose Up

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

-- +goose Down

DROP TABLE followups;
