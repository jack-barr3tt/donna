-- +goose Up

UPDATE memories
SET content = CASE
  WHEN btrim(subject) = '' THEN content
  WHEN content ILIKE btrim(subject) || '%' THEN content
  ELSE btrim(subject) || ': ' || content
END;

DROP TRIGGER memories_set_search ON memories;
DROP FUNCTION memories_set_search();

-- +goose StatementBegin
CREATE FUNCTION memories_set_search() RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
  NEW.search :=
    setweight(to_tsvector('english'::regconfig, coalesce(NEW.content, '')), 'A')
    || setweight(to_tsvector('english'::regconfig, coalesce(array_to_string(NEW.tags, ' '), '')), 'B');
  RETURN NEW;
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER memories_set_search
  BEFORE INSERT OR UPDATE OF content, tags ON memories
  FOR EACH ROW
  EXECUTE FUNCTION memories_set_search();

UPDATE memories SET content = content;
UPDATE memories SET embedding = NULL, embedding_model = NULL;

ALTER TABLE memories DROP COLUMN subject;

-- +goose Down

ALTER TABLE memories ADD COLUMN subject text NOT NULL DEFAULT '';
ALTER TABLE memories ALTER COLUMN subject DROP DEFAULT;

DROP TRIGGER memories_set_search ON memories;
DROP FUNCTION memories_set_search();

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

UPDATE memories SET content = content;
