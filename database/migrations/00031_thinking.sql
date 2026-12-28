-- +goose Up

ALTER TABLE threads DROP CONSTRAINT threads_status_check;

UPDATE threads SET status = 'thinking' WHERE status = 'triaging';

ALTER TABLE threads ADD CONSTRAINT threads_status_check CHECK (status IN (
  'received',
  'awaiting_transcript',
  'awaiting_attachments',
  'queued',
  'thinking',
  'clarifying',
  'awaiting_approval',
  'executing',
  'paused',
  'actioned',
  'no_action',
  'failed',
  'dismissed'
));

-- +goose Down

ALTER TABLE threads DROP CONSTRAINT threads_status_check;

UPDATE threads SET status = 'triaging' WHERE status = 'thinking';

ALTER TABLE threads ADD CONSTRAINT threads_status_check CHECK (status IN (
  'received',
  'awaiting_transcript',
  'awaiting_attachments',
  'queued',
  'triaging',
  'clarifying',
  'awaiting_approval',
  'executing',
  'paused',
  'actioned',
  'no_action',
  'failed',
  'dismissed'
));
