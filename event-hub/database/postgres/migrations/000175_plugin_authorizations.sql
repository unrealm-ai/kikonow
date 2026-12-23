-- +goose Up
CREATE TABLE platform_plugin_authorizations (
 id uuid PRIMARY KEY,
 workspace_id uuid NOT NULL REFERENCES platform_workspaces(id),
 plugin_id uuid NOT NULL,
 agent_id uuid,
 definition_version_id uuid NOT NULL,
 auth_target jsonb NOT NULL CHECK(jsonb_typeof(auth_target)='object'),
 name text NOT NULL,
 auth_method text NOT NULL CHECK (auth_method IN ('bearer','api_key','oauth')),
 version bigint NOT NULL CHECK (version > 0),
 credential_revision bigint NOT NULL CHECK (credential_revision > 0),
 enabled boolean NOT NULL,
 validated boolean NOT NULL,
 credential bytea NOT NULL,
 granted_scopes text NOT NULL,
 external_account text NOT NULL,
 oauth_app_pin text NOT NULL DEFAULT '',
 expires_at timestamptz,
 UNIQUE(workspace_id,plugin_id,id),
 FOREIGN KEY(plugin_id,definition_version_id) REFERENCES platform_plugin_versions(plugin_id,id),
 FOREIGN KEY(workspace_id,agent_id) REFERENCES platform_agents(workspace_id,id)
);
CREATE TRIGGER check_plugin_owner BEFORE INSERT OR UPDATE ON platform_plugin_authorizations
 FOR EACH ROW EXECUTE FUNCTION platform_check_plugin_owner();

ALTER TABLE platform_plugin_connections
 ADD COLUMN authorization_id uuid,
 ADD COLUMN default_connection boolean NOT NULL DEFAULT true,
 ADD CONSTRAINT plugin_connection_authorization_fk FOREIGN KEY(workspace_id,plugin_id,authorization_id)
 REFERENCES platform_plugin_authorizations(workspace_id,plugin_id,id);

-- Retain the original ID used to encrypt the credential and every existing
-- catalogue ID used by admitted work. Independent connections stay independent.
INSERT INTO platform_plugin_authorizations(id,workspace_id,plugin_id,agent_id,definition_version_id,
 name,auth_method,version,credential_revision,enabled,validated,credential,granted_scopes,external_account,expires_at,auth_target)
 SELECT c.id,c.workspace_id,c.plugin_id,c.agent_id,c.plugin_version_id,c.name,c.auth_method,c.version,c.credential_revision,
 c.enabled,c.validated,c.credential,c.granted_scopes,c.external_account,c.expires_at,
 jsonb_build_object('endpoint',COALESCE(tenant.endpoint,v.endpoint),'method',c.auth_method,'header',lower(v.header_name))
 || CASE WHEN c.auth_method <> 'oauth' THEN '{}'::jsonb
 WHEN p.workspace_id IS NULL AND p.builtin_key='github' AND v.endpoint='https://api.githubcopilot.com/mcp/readonly'
 THEN jsonb_build_object('issuer','https://github.com/login/oauth','resource',v.endpoint,'scopes','offline_access')
 ELSE jsonb_build_object(
   'issuer',COALESCE(app.issuer,v.oauth_issuer),'resource',COALESCE(tenant.endpoint,v.oauth_resource),
   'client_id',COALESCE(app.client_id,''),'oauth_app_id',COALESCE(app.id::text,''),
   'scopes',COALESCE((SELECT string_agg(DISTINCT scope COLLATE "C",' ' ORDER BY scope COLLATE "C")
       FROM regexp_split_to_table(COALESCE(tenant.scopes,v.oauth_scopes),'[[:space:]]+') scope WHERE scope<>''),''))
 END
 FROM platform_plugin_connections c JOIN platform_plugins p ON p.id=c.plugin_id
 JOIN platform_plugin_versions v ON v.id=c.plugin_version_id
 LEFT JOIN platform_catalog_oauth_settings tenant ON tenant.workspace_id=c.workspace_id AND tenant.plugin_version_id=v.id
 LEFT JOIN platform_plugin_oauth_clients app ON app.id=COALESCE(tenant.client_id,v.oauth_client_id)
 WHERE c.credential_source_id IS NULL AND c.auth_method<>'none';

UPDATE platform_plugin_connections c SET authorization_id=a.id,credential=''::bytea
 FROM platform_plugin_authorizations a
 WHERE a.id=COALESCE(c.credential_source_id,c.id);
UPDATE platform_plugin_connections SET credential=''::bytea WHERE auth_method='none';

DROP VIEW platform_plugin_effective_connections;
ALTER TABLE platform_plugin_connections DROP CONSTRAINT plugin_connection_alias_no_secret,
 DROP CONSTRAINT plugin_connection_credential_source_fk, DROP COLUMN credential_source_id,
 ADD CONSTRAINT plugin_connection_no_inline_secret CHECK (octet_length(credential)=0);
DROP INDEX plugin_connections_workspace_version;
DROP INDEX plugin_connections_agent_version;
CREATE UNIQUE INDEX plugin_connections_workspace_version ON platform_plugin_connections(workspace_id,plugin_id,plugin_version_id)
 WHERE agent_id IS NULL AND default_connection;
CREATE UNIQUE INDEX plugin_connections_agent_version ON platform_plugin_connections(workspace_id,agent_id,plugin_id,plugin_version_id)
 WHERE agent_id IS NOT NULL AND default_connection;
CREATE UNIQUE INDEX plugin_connections_authorization_version ON platform_plugin_connections(authorization_id,plugin_version_id);

ALTER TABLE platform_agent_plugin_connection_settings
 DROP CONSTRAINT platform_agent_plugin_connection_settings_source_check,
 ADD CHECK(source IN ('workspace','agent','none')),
 ADD COLUMN authorization_id uuid,
 ADD FOREIGN KEY(workspace_id,plugin_id,authorization_id) REFERENCES platform_plugin_authorizations(workspace_id,plugin_id,id),
 ADD CHECK(authorization_id IS NULL OR source='workspace');
CREATE INDEX plugin_connection_settings_authorization ON platform_agent_plugin_connection_settings(authorization_id)
 WHERE authorization_id IS NOT NULL;

CREATE VIEW platform_plugin_effective_connections AS
 SELECT c.id,c.workspace_id,c.agent_id,c.plugin_id,c.plugin_version_id,
 COALESCE(a.name,c.name) AS name,COALESCE(a.version,c.version) AS version,
 COALESCE(a.enabled,true) AND c.enabled AS enabled,COALESCE(a.validated,true) AND c.validated AS validated,
 CASE WHEN COALESCE(a.enabled,c.enabled) THEN c.tools ELSE '[]'::jsonb END AS tools,
 COALESCE(a.credential,c.credential) AS credential,c.validated_at,c.owner_type,
 COALESCE(a.credential_revision,c.credential_revision) AS credential_revision,
 COALESCE(a.granted_scopes,c.granted_scopes) AS granted_scopes,
 CASE WHEN a.id IS NOT NULL THEN a.expires_at ELSE c.expires_at END AS expires_at,
 COALESCE(a.external_account,c.external_account) AS external_account,COALESCE(a.auth_method,c.auth_method) AS auth_method,
 c.authorization_id,COALESCE(a.definition_version_id,c.plugin_version_id) AS credential_version_id,c.default_connection,COALESCE(a.oauth_app_pin,'') AS oauth_app_pin,a.auth_target
 FROM platform_plugin_connections c LEFT JOIN platform_plugin_authorizations a
 ON a.id=c.authorization_id AND a.workspace_id=c.workspace_id AND a.plugin_id=c.plugin_id
 AND a.agent_id IS NOT DISTINCT FROM c.agent_id
 WHERE c.authorization_id IS NULL OR a.id IS NOT NULL;

ALTER TABLE platform_plugin_oauth_attempts ADD COLUMN authorization_id uuid,
 ADD COLUMN create_authorization boolean NOT NULL DEFAULT false;
ALTER TABLE platform_capability_package_plugins ADD COLUMN tool_grants jsonb,
 ADD CHECK(tool_grants IS NULL OR jsonb_typeof(tool_grants)='array');

-- +goose Down
-- Restoring the previous schema would collapse independent grants and bindings.
-- +goose StatementBegin
DO $$ BEGIN
 RAISE EXCEPTION 'plugin authorizations require a data-preserving rollback migration';
END $$;
-- +goose StatementEnd
