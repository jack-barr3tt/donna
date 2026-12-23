-- +goose Up

CREATE INDEX memories_embedding_hnsw_idx
  ON memories USING hnsw (embedding vector_cosine_ops)
  WHERE embedding IS NOT NULL AND deleted_at IS NULL;

-- +goose Down

DROP INDEX memories_embedding_hnsw_idx;
