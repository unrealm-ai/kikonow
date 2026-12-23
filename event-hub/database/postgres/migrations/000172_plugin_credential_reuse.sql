-- +goose Up
-- Keep version-specific tool discovery, but share one credential and its
-- revocation/rotation version across explicitly upgraded connections.
ALTER TABLE platform_plugin_connections ADD COLUMN credential_source_id uuid,
 ADD CONSTRAINT plugin_connection_credential_source_fk FOREIGN KEY(workspace_id,credential_source_id)
 REFERENCES platform_plugin_connections(workspace_id,id) ON DELETE CASCADE,
 ADD CONSTRAINT plugin_connection_alias_no_secret CHECK(credential_source_id IS NULL OR
 (credential_source_id<>id AND octet_length(credential)=0));

CREATE VIEW platform_plugin_effective_connections AS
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
-- A downgrade must not silently discard or duplicate live grants.
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT FROM platform_plugin_connections WHERE credential_source_id IS NOT NULL) THEN
  RAISE EXCEPTION 'plugin credential aliases are in use';
 END IF;
END $$;
-- +goose StatementEnd
DROP VIEW platform_plugin_effective_connections;
ALTER TABLE platform_plugin_connections DROP CONSTRAINT plugin_connection_alias_no_secret,
 DROP CONSTRAINT plugin_connection_credential_source_fk,DROP COLUMN credential_source_id;
