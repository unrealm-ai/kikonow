-- +goose Up
ALTER TABLE platform_plugin_versions
 DROP CONSTRAINT platform_plugin_versions_check,
 ADD CONSTRAINT platform_plugin_versions_check CHECK (
   (execution_kind='remote' AND distribution='manual' AND handler_key IS NULL)
   OR (execution_kind='platform_managed' AND distribution='all_agents' AND workspace_id IS NULL AND handler_key IS NOT NULL)
   OR (execution_kind='cli' AND distribution='manual' AND workspace_id IS NULL AND handler_key IS NULL AND endpoint LIKE 'cli://%')
 );

-- +goose Down
-- Refuse to downgrade while CLI versions are referenced. Never reinterpret them as remote MCP.
ALTER TABLE platform_plugin_versions
 DROP CONSTRAINT platform_plugin_versions_check,
 ADD CONSTRAINT platform_plugin_versions_check CHECK (
   (execution_kind='remote' AND distribution='manual' AND handler_key IS NULL)
   OR (execution_kind='platform_managed' AND distribution='all_agents' AND workspace_id IS NULL AND handler_key IS NOT NULL)
 );
