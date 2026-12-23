-- +goose Up

DROP INDEX memories_kind_idx;
ALTER TABLE memories DROP CONSTRAINT memories_kind_check;
ALTER TABLE memories DROP COLUMN kind;

-- +goose Down

ALTER TABLE memories ADD COLUMN kind text NOT NULL DEFAULT 'fact';
ALTER TABLE memories ALTER COLUMN kind DROP DEFAULT;
ALTER TABLE memories ADD CONSTRAINT memories_kind_check CHECK (
  kind IN ('person', 'place', 'preference', 'routine', 'fact', 'instruction')
);
CREATE INDEX memories_kind_idx ON memories (kind);
