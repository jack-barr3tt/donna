-- +goose Up

ALTER TABLE threads
  ADD COLUMN summary text,
  ADD COLUMN summary_stage text,
  ADD COLUMN summary_job_id bigint,
  ADD CONSTRAINT threads_summary_stage_check CHECK (
    summary_stage IS NULL OR summary_stage IN ('initial', 'refined')
  );

-- +goose Down

ALTER TABLE threads
  DROP CONSTRAINT threads_summary_stage_check,
  DROP COLUMN summary_job_id,
  DROP COLUMN summary_stage,
  DROP COLUMN summary;
