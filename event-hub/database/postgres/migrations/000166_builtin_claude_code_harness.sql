-- +goose Up
ALTER TABLE platform_agents
  DROP CONSTRAINT platform_agents_harness_check,
  ADD CONSTRAINT platform_agents_harness_check CHECK (harness IN ('pi', 'codex', 'claude_code'));

-- +goose Down
ALTER TABLE platform_agents
  DROP CONSTRAINT platform_agents_harness_check,
  ADD CONSTRAINT platform_agents_harness_check CHECK (harness IN ('pi', 'codex'));
