-- +goose Up
ALTER TABLE platform_agents
  DROP CONSTRAINT platform_agents_check1,
  ADD CONSTRAINT platform_agents_reasoning_effort_check CHECK (
    reasoning_effort = ''
    OR (harness = 'pi' AND reasoning_effort IN ('off', 'minimal', 'low', 'medium', 'high', 'xhigh', 'max'))
    OR (harness = 'claude_code' AND reasoning_effort IN ('low', 'medium', 'high', 'xhigh', 'max'))
    OR (harness = 'codex' AND (
      (model_profile_id IS NOT NULL AND reasoning_effort ~ '^[a-z][a-z0-9_-]{0,31}$')
      OR (platform_model_id IS NOT NULL AND reasoning_effort IN ('low', 'medium', 'high', 'xhigh'))
    ))
  );

-- +goose Down
ALTER TABLE platform_agents
  DROP CONSTRAINT platform_agents_reasoning_effort_check,
  ADD CONSTRAINT platform_agents_check1 CHECK (
    reasoning_effort = ''
    OR (harness = 'codex' AND model_profile_id IS NOT NULL AND reasoning_effort ~ '^[a-z][a-z0-9_-]{0,31}$')
  );
