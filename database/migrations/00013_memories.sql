-- +goose Up

CREATE TABLE memories (
  id uuid PRIMARY KEY,
  kind text NOT NULL,
  subject text NOT NULL,
  content text NOT NULL,
  tags text[] NOT NULL DEFAULT '{}',
  pinned boolean NOT NULL DEFAULT false,
  confirmed boolean NOT NULL DEFAULT false,
  source_capture_id uuid,
  embedding vector(768),
  embedding_model text,
  search tsvector NOT NULL,
  last_used_at timestamptz,
  use_count integer NOT NULL DEFAULT 0,
  client_time timestamptz NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT memories_kind_check CHECK (
    kind IN ('person', 'place', 'preference', 'routine', 'fact', 'instruction')
  )
);

-- +goose StatementBegin
CREATE FUNCTION memories_set_search() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  NEW.search :=
    setweight(to_tsvector('english'::regconfig, coalesce(NEW.subject, '')), 'A')
    || setweight(to_tsvector('english'::regconfig, coalesce(NEW.content, '')), 'B')
    || setweight(to_tsvector('english'::regconfig, coalesce(array_to_string(NEW.tags, ' '), '')), 'C');
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER memories_set_search
  BEFORE INSERT OR UPDATE OF subject, content, tags ON memories
  FOR EACH ROW
  EXECUTE FUNCTION memories_set_search();

CREATE TRIGGER memories_set_sync_seq
  BEFORE INSERT OR UPDATE ON memories
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX memories_seq_idx ON memories (seq);
CREATE INDEX memories_search_idx ON memories USING gin (search);
CREATE INDEX memories_kind_idx ON memories (kind);

CREATE TABLE memory_links (
  id uuid PRIMARY KEY,
  from_id uuid NOT NULL REFERENCES memories (id),
  to_id uuid NOT NULL REFERENCES memories (id),
  relation text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  updated_at timestamptz NOT NULL DEFAULT now(),
  seq bigint NOT NULL,
  deleted_at timestamptz,
  CONSTRAINT memory_links_distinct_check CHECK (from_id <> to_id)
);

CREATE UNIQUE INDEX memory_links_live_unique
  ON memory_links (from_id, to_id, relation)
  WHERE deleted_at IS NULL;

CREATE TRIGGER memory_links_set_sync_seq
  BEFORE INSERT OR UPDATE ON memory_links
  FOR EACH ROW
  EXECUTE FUNCTION set_sync_seq();

CREATE INDEX memory_links_seq_idx ON memory_links (seq);
CREATE INDEX memory_links_from_id_idx ON memory_links (from_id);
CREATE INDEX memory_links_to_id_idx ON memory_links (to_id);

-- +goose Down

DROP TABLE memory_links;
DROP TABLE memories;
DROP FUNCTION memories_set_search();
