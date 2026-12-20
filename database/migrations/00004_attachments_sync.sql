-- +goose Up

ALTER TABLE attachments ADD COLUMN seq bigint;
ALTER TABLE attachments ADD COLUMN deleted_at timestamptz;

UPDATE attachments SET seq = nextval('sync_seq') WHERE seq IS NULL;

ALTER TABLE attachments ALTER COLUMN seq SET NOT NULL;

CREATE TRIGGER attachments_set_sync_seq
  BEFORE INSERT OR UPDATE ON attachments
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX attachments_seq_idx ON attachments (seq);

-- +goose Down

DROP INDEX attachments_seq_idx;
DROP TRIGGER attachments_set_sync_seq ON attachments;
ALTER TABLE attachments DROP COLUMN deleted_at;
ALTER TABLE attachments DROP COLUMN seq;
