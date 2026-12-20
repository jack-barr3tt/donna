-- +goose Up

CREATE INDEX captures_seq_idx ON captures (seq);

-- +goose Down

DROP INDEX captures_seq_idx;
