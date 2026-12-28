-- +goose Up

ALTER TABLE captures RENAME TO threads;
ALTER TABLE threads RENAME COLUMN parent_capture_id TO parent_thread_id;
ALTER TABLE threads RENAME CONSTRAINT captures_pkey TO threads_pkey;
ALTER TABLE threads RENAME CONSTRAINT captures_parent_capture_id_fkey TO threads_parent_thread_id_fkey;
ALTER TABLE threads RENAME CONSTRAINT captures_transcript_source_check TO threads_transcript_source_check;
ALTER TABLE threads RENAME CONSTRAINT captures_trust_check TO threads_trust_check;
ALTER TABLE threads RENAME CONSTRAINT captures_status_check TO threads_status_check;
ALTER TRIGGER captures_set_sync_seq ON threads RENAME TO threads_set_sync_seq;
ALTER INDEX captures_seq_idx RENAME TO threads_seq_idx;

ALTER TABLE attachments RENAME COLUMN capture_id TO thread_id;
ALTER TABLE attachments RENAME CONSTRAINT attachments_capture_id_fkey TO attachments_thread_id_fkey;

ALTER TABLE agent_runs RENAME COLUMN capture_id TO thread_id;
ALTER TABLE agent_runs RENAME CONSTRAINT agent_runs_capture_id_fkey TO agent_runs_thread_id_fkey;
ALTER INDEX agent_runs_capture_id_idx RENAME TO agent_runs_thread_id_idx;

ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_trigger_check;
UPDATE agent_runs SET trigger = 'thread' WHERE trigger = 'capture';
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_trigger_check CHECK (
  trigger IN ('thread', 'answer', 'plan_finished', 'requeue', 'undo', 'retry', 'followup')
);

ALTER TABLE plans RENAME COLUMN capture_id TO thread_id;
ALTER TABLE plans RENAME CONSTRAINT plans_capture_id_fkey TO plans_thread_id_fkey;
ALTER INDEX plans_capture_id_idx RENAME TO plans_thread_id_idx;

ALTER TABLE tool_calls RENAME COLUMN capture_id TO thread_id;
ALTER TABLE tool_calls RENAME CONSTRAINT tool_calls_capture_id_fkey TO tool_calls_thread_id_fkey;
ALTER INDEX tool_calls_capture_id_idx RENAME TO tool_calls_thread_id_idx;

ALTER TABLE clarifications RENAME COLUMN capture_id TO thread_id;
ALTER TABLE clarifications RENAME CONSTRAINT clarifications_capture_id_fkey TO clarifications_thread_id_fkey;
ALTER INDEX clarifications_capture_id_idx RENAME TO clarifications_thread_id_idx;

ALTER TABLE followups RENAME COLUMN parent_capture_id TO parent_thread_id;
ALTER TABLE followups RENAME COLUMN capture_id TO thread_id;
ALTER TABLE followups RENAME CONSTRAINT followups_parent_capture_id_fkey TO followups_parent_thread_id_fkey;
ALTER TABLE followups RENAME CONSTRAINT followups_capture_id_fkey TO followups_thread_id_fkey;
ALTER INDEX followups_parent_capture_id_idx RENAME TO followups_parent_thread_id_idx;
ALTER INDEX followups_capture_id_idx RENAME TO followups_thread_id_idx;

ALTER TABLE memories RENAME COLUMN source_capture_id TO source_thread_id;

UPDATE robots SET endpoints = ARRAY(
  SELECT CASE e
    WHEN 'CreateCapture' THEN 'CreateThread'
    WHEN 'GetCapture' THEN 'GetThread'
    WHEN 'ListCaptures' THEN 'ListThreads'
    WHEN 'RetryCapture' THEN 'RetryThread'
    ELSE e
  END
  FROM unnest(endpoints) AS e
);

-- +goose Down

UPDATE robots SET endpoints = ARRAY(
  SELECT CASE e
    WHEN 'CreateThread' THEN 'CreateCapture'
    WHEN 'GetThread' THEN 'GetCapture'
    WHEN 'ListThreads' THEN 'ListCaptures'
    WHEN 'RetryThread' THEN 'RetryCapture'
    ELSE e
  END
  FROM unnest(endpoints) AS e
);

ALTER TABLE memories RENAME COLUMN source_thread_id TO source_capture_id;

ALTER INDEX followups_thread_id_idx RENAME TO followups_capture_id_idx;
ALTER INDEX followups_parent_thread_id_idx RENAME TO followups_parent_capture_id_idx;
ALTER TABLE followups RENAME CONSTRAINT followups_thread_id_fkey TO followups_capture_id_fkey;
ALTER TABLE followups RENAME CONSTRAINT followups_parent_thread_id_fkey TO followups_parent_capture_id_fkey;
ALTER TABLE followups RENAME COLUMN thread_id TO capture_id;
ALTER TABLE followups RENAME COLUMN parent_thread_id TO parent_capture_id;

ALTER INDEX clarifications_thread_id_idx RENAME TO clarifications_capture_id_idx;
ALTER TABLE clarifications RENAME CONSTRAINT clarifications_thread_id_fkey TO clarifications_capture_id_fkey;
ALTER TABLE clarifications RENAME COLUMN thread_id TO capture_id;

ALTER INDEX tool_calls_thread_id_idx RENAME TO tool_calls_capture_id_idx;
ALTER TABLE tool_calls RENAME CONSTRAINT tool_calls_thread_id_fkey TO tool_calls_capture_id_fkey;
ALTER TABLE tool_calls RENAME COLUMN thread_id TO capture_id;

ALTER INDEX plans_thread_id_idx RENAME TO plans_capture_id_idx;
ALTER TABLE plans RENAME CONSTRAINT plans_thread_id_fkey TO plans_capture_id_fkey;
ALTER TABLE plans RENAME COLUMN thread_id TO capture_id;

ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_trigger_check;
UPDATE agent_runs SET trigger = 'capture' WHERE trigger = 'thread';
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_trigger_check CHECK (
  trigger IN ('capture', 'answer', 'plan_finished', 'requeue', 'undo', 'retry', 'followup')
);

ALTER INDEX agent_runs_thread_id_idx RENAME TO agent_runs_capture_id_idx;
ALTER TABLE agent_runs RENAME CONSTRAINT agent_runs_thread_id_fkey TO agent_runs_capture_id_fkey;
ALTER TABLE agent_runs RENAME COLUMN thread_id TO capture_id;

ALTER TABLE attachments RENAME CONSTRAINT attachments_thread_id_fkey TO attachments_capture_id_fkey;
ALTER TABLE attachments RENAME COLUMN thread_id TO capture_id;

ALTER INDEX threads_seq_idx RENAME TO captures_seq_idx;
ALTER TRIGGER threads_set_sync_seq ON threads RENAME TO captures_set_sync_seq;
ALTER TABLE threads RENAME CONSTRAINT threads_status_check TO captures_status_check;
ALTER TABLE threads RENAME CONSTRAINT threads_trust_check TO captures_trust_check;
ALTER TABLE threads RENAME CONSTRAINT threads_transcript_source_check TO captures_transcript_source_check;
ALTER TABLE threads RENAME CONSTRAINT threads_parent_thread_id_fkey TO captures_parent_capture_id_fkey;
ALTER TABLE threads RENAME CONSTRAINT threads_pkey TO captures_pkey;
ALTER TABLE threads RENAME COLUMN parent_thread_id TO parent_capture_id;
ALTER TABLE threads RENAME TO captures;
