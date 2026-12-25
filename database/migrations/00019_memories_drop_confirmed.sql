-- +goose Up

ALTER TABLE memories DROP COLUMN confirmed;

-- +goose Down

ALTER TABLE memories ADD COLUMN confirmed boolean NOT NULL DEFAULT false;
