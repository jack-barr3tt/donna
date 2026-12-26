-- +goose Up

ALTER TABLE memories DROP COLUMN pinned;

-- +goose Down

ALTER TABLE memories ADD COLUMN pinned boolean NOT NULL DEFAULT false;
