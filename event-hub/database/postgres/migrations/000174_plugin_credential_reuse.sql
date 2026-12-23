-- +goose Up
-- Main owns 172/173 (official CLI). A pre-release deployment instead applied
-- the credential alias DDL at version 172. Reconcile both histories before
-- moving credentials into independent authorizations; never edit Goose history.
ALTER TABLE platform_plugin_versions
 DROP CONSTRAINT platform_plugin_versions_check,
 ADD CONSTRAINT platform_plugin_versions_check CHECK (
   (execution_kind='remote' AND distribution='manual' AND handler_key IS NULL)
   OR (execution_kind='platform_managed' AND distribution='all_agents' AND workspace_id IS NULL AND handler_key IS NOT NULL)
   OR (execution_kind='cli' AND distribution='manual' AND workspace_id IS NULL AND handler_key IS NULL AND endpoint LIKE 'cli://%')
 );

-- +goose StatementBegin
DO $$ BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_attribute WHERE attrelid='platform_plugin_connections'::regclass AND attname='credential_source_id' AND NOT attisdropped) THEN
  ALTER TABLE platform_plugin_connections ADD COLUMN credential_source_id uuid,
 ADD CONSTRAINT plugin_connection_credential_source_fk FOREIGN KEY(workspace_id,credential_source_id)
 REFERENCES platform_plugin_connections(workspace_id,id) ON DELETE CASCADE,
 ADD CONSTRAINT plugin_connection_alias_no_secret CHECK(credential_source_id IS NULL OR
 (credential_source_id<>id AND octet_length(credential)=0));
 END IF;
END $$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW platform_plugin_effective_connections AS
 SELECT c.id,c.workspace_id,c.agent_id,c.plugin_id,c.plugin_version_id,
 root.name,root.version,root.enabled AND c.enabled AS enabled,
 root.validated AND c.validated AS validated,CASE WHEN root.enabled THEN c.tools ELSE '[]'::jsonb END AS tools,root.credential,c.validated_at,
 c.owner_type,root.credential_revision,root.granted_scopes,root.expires_at,
 root.external_account,root.auth_method,c.credential_source_id,
 root.plugin_version_id AS credential_version_id
 FROM platform_plugin_connections c JOIN platform_plugin_connections root
 ON root.workspace_id=c.workspace_id AND root.id=COALESCE(c.credential_source_id,c.id)
 AND root.plugin_id=c.plugin_id AND root.agent_id IS NOT DISTINCT FROM c.agent_id
 AND root.credential_source_id IS NULL;

-- +goose Down
-- This bridge normalizes two distinct deployed histories; rollback cannot infer
-- which version-172 layout existed before it.
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'credential migration bridge requires a data-preserving rollback';
END $$;
-- +goose StatementEnd
