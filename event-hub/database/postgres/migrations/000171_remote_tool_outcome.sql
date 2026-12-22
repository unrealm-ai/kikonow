-- +goose Up
ALTER TABLE manager_capability_calls DROP CONSTRAINT manager_capability_calls_status_check;
ALTER TABLE manager_capability_calls ADD CONSTRAINT manager_capability_calls_status_check
 CHECK (status IN ('denied','authorized','succeeded','failed','unknown'));

-- Old calls on the official GitHub readonly endpoint cannot have changed a repository.
UPDATE manager_capability_calls c SET status='failed',error_code='mcp_outcome_unavailable',finished_at=now()
 FROM manager_turns t, platform_plugins p, platform_plugin_versions v
 WHERE c.turn_id=t.id AND t.finished_at IS NOT NULL AND c.status='authorized'
 AND c.plugin_id=p.id AND p.builtin_key='github'
 AND c.plugin_version_id=v.id AND v.plugin_id=p.id AND v.endpoint='https://api.githubcopilot.com/mcp/readonly'
 AND c.tool_name NOT IN ('github_create_issue','github_add_comment','github_create_pull_request','github_push_commit');

-- Preserve unresolved effects for all other completed Turns, and accept a late
-- original scoped receipt through normal repository code.
UPDATE manager_capability_calls c SET status='unknown',error_code='turn_finished_without_receipt',finished_at=now()
 FROM manager_turns t WHERE c.turn_id=t.id AND t.finished_at IS NOT NULL AND c.status='authorized';
UPDATE manager_turns t SET has_unknown_tool_results=true
 WHERE EXISTS (SELECT 1 FROM manager_capability_calls c WHERE c.turn_id=t.id AND c.status='unknown');
-- Remote uncertainty belongs to its call/Turn, not the Session admission gate.
UPDATE manager_sessions SET block_reason=NULL WHERE block_reason='remote_tool_outcome_unknown';

-- +goose Down
-- Restore the old conservative representation; never convert unknown to success.
UPDATE manager_sessions s SET block_reason='remote_tool_outcome_unknown'
 WHERE s.block_reason IS NULL AND s.active_turn_id IS NULL
 AND EXISTS (SELECT 1 FROM manager_capability_calls c WHERE c.session_id=s.id AND c.status='unknown');
UPDATE manager_capability_calls SET status='authorized',finished_at=NULL WHERE status='unknown';
ALTER TABLE manager_capability_calls DROP CONSTRAINT manager_capability_calls_status_check;
ALTER TABLE manager_capability_calls ADD CONSTRAINT manager_capability_calls_status_check
 CHECK (status IN ('denied','authorized','succeeded','failed'));
