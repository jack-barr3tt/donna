-- +goose Up

-- +goose StatementBegin
CREATE FUNCTION notify_thread_change() RETURNS trigger
LANGUAGE plpgsql
AS $$
DECLARE
  cid uuid;
BEGIN
  IF TG_TABLE_NAME = 'threads' THEN
    cid := COALESCE(NEW.id, OLD.id);
  ELSIF TG_TABLE_NAME = 'question_answers' THEN
    SELECT thread_id INTO cid
    FROM questions
    WHERE id = COALESCE(NEW.question_id, OLD.question_id);
  ELSE
    cid := COALESCE(NEW.thread_id, OLD.thread_id);
  END IF;

  IF cid IS NOT NULL THEN
    PERFORM pg_notify('donna_thread', cid::text);
  END IF;

  RETURN COALESCE(NEW, OLD);
END;
$$;
-- +goose StatementEnd

CREATE TRIGGER threads_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON threads
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER agent_runs_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON agent_runs
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER plans_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON plans
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER tool_calls_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON tool_calls
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER questions_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON questions
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

CREATE TRIGGER question_answers_notify_change
  AFTER INSERT OR UPDATE OR DELETE ON question_answers
  FOR EACH ROW
  EXECUTE FUNCTION notify_thread_change();

-- +goose Down

DROP TRIGGER IF EXISTS question_answers_notify_change ON question_answers;
DROP TRIGGER IF EXISTS questions_notify_change ON questions;
DROP TRIGGER IF EXISTS tool_calls_notify_change ON tool_calls;
DROP TRIGGER IF EXISTS plans_notify_change ON plans;
DROP TRIGGER IF EXISTS agent_runs_notify_change ON agent_runs;
DROP TRIGGER IF EXISTS threads_notify_change ON threads;
DROP FUNCTION IF EXISTS notify_thread_change();
