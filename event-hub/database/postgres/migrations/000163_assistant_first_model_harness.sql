-- +goose Up
-- Only the designated unbound assistant can acquire its harness when selecting its first model.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_lock_employee_harness() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.harness IS DISTINCT FROM OLD.harness AND NOT (
  OLD.follows_default_model AND NOT NEW.follows_default_model
  AND EXISTS (SELECT FROM platform_workspaces WHERE id=OLD.workspace_id AND assistant_agent_id=OLD.id)
  AND NEW.harness='codex' AND EXISTS (
   SELECT FROM platform_model_profiles WHERE workspace_id=OLD.workspace_id
    AND id=NEW.model_profile_id AND protocol='codex_local' AND enabled AND validated
  )
 ) THEN
  RAISE EXCEPTION 'employee harness is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_lock_employee_harness() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.harness IS DISTINCT FROM OLD.harness THEN
  RAISE EXCEPTION 'employee harness is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END
$$;
-- +goose StatementEnd
