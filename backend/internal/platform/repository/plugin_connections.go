package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

const connectionColumns = `id,COALESCE(agent_id::text,''),plugin_id,plugin_version_id,name,version,enabled,validated,tools,credential,validated_at,owner_type,credential_revision,granted_scopes,expires_at,external_account,auth_method,COALESCE(authorization_id::text,''),credential_version_id,NOT default_connection,oauth_app_pin,auth_target`
const sharedAgentCount = `(SELECT count(DISTINCT pkg.agent_id)
 FROM platform_capability_package_plugins b JOIN platform_capability_packages pkg ON pkg.id=b.package_id
 JOIN platform_plugin_effective_connections v ON v.workspace_id=b.workspace_id AND v.plugin_id=b.plugin_id AND v.plugin_version_id=b.version_id AND v.agent_id IS NULL
 LEFT JOIN platform_agent_plugin_connection_settings selection ON selection.workspace_id=b.workspace_id AND selection.agent_id=pkg.agent_id AND selection.plugin_id=b.plugin_id
 WHERE c.agent_id IS NULL AND v.workspace_id=c.workspace_id AND v.plugin_id=c.plugin_id
 AND COALESCE(v.authorization_id,v.id)=COALESCE(c.authorization_id,c.id)
 AND pkg.agent_id IS NOT NULL AND COALESCE(selection.source,'workspace')='workspace'
 AND ((selection.authorization_id IS NULL AND v.default_connection) OR selection.authorization_id=v.authorization_id))`

func scanConnection(row scanner, extra ...any) (service.PluginAccount, error) {
	var p service.PluginAccount
	var tools, target []byte
	dest := []any{&p.ID, &p.AgentID, &p.PluginID, &p.PluginVersionID, &p.Name, &p.Version, &p.Enabled, &p.Validated, &tools, &p.Credential, &p.ValidatedAt, &p.Source, &p.CredentialRevision, &p.GrantedScopes, &p.ExpiresAt, &p.ExternalAccount, &p.AuthMethod, &p.AuthorizationID, &p.CredentialVersionID, &p.Named, &p.OAuthAppPin, &target}
	e := row.Scan(append(dest, extra...)...)
	if e == nil {
		e = json.Unmarshal(tools, &p.Tools)
	}
	if e == nil && target != nil {
		e = json.Unmarshal(target, &p.Target)
	}
	return p, workspaceDBError(e)
}
func (t *pluginTx) Account(ctx context.Context, agent, plugin, version string, grants ...string) (service.PluginAccount, error) {
	grant := ""
	if len(grants) != 0 {
		grant = grants[0]
	}
	if agent == "" && version != "" && grant == "" {
		if err := installPublicConnection(ctx, t.model.tx, t.model.workspace, plugin, version); err != nil {
			return service.PluginAccount{}, err
		}
	}
	const predicate = `c.workspace_id=$1 AND c.agent_id IS NOT DISTINCT FROM NULLIF($2,'')::uuid AND c.plugin_id=$3
 AND (NULLIF($4,'')::uuid IS NULL OR c.plugin_version_id=NULLIF($4,'')::uuid)
 AND (CASE WHEN $5='' THEN c.default_connection ELSE c.authorization_id=NULLIF($5,'')::uuid END)`
	args := []any{t.model.workspace, agent, plugin, version, grant}
	if e := t.lockSelectedAuthorizations(ctx, predicate, args...); e != nil {
		return service.PluginAccount{}, e
	}
	rows, e := t.model.tx.QueryContext(ctx, `SELECT `+connectionColumns+` FROM platform_plugin_effective_connections c WHERE `+predicate+` LIMIT 2`, args...)
	if e != nil {
		return service.PluginAccount{}, e
	}
	defer rows.Close() //nolint:errcheck // rows.Err is checked below.
	if !rows.Next() {
		if e = rows.Err(); e != nil {
			return service.PluginAccount{}, e
		}
		return service.PluginAccount{}, service.ErrWorkspaceMissing
	}
	p, e := scanConnection(rows)
	if e != nil {
		return p, e
	}
	if rows.Next() {
		return p, service.Fail("plugin_version_required", 409, "请指定插件版本")
	}
	return p, rows.Err()
}
func (t *pluginTx) lockSelectedAuthorizations(ctx context.Context, predicate string, args ...any) (err error) {
	rows, err := t.model.tx.QueryContext(ctx, `SELECT a.id FROM platform_plugin_connections c
 JOIN platform_plugin_authorizations a ON a.id=c.authorization_id WHERE `+predicate+` ORDER BY a.id FOR UPDATE OF a`, args...)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
	}
	return rows.Err()
}

func (t *pluginTx) ManagedAccount(ctx context.Context, agent, plugin, version string, grants ...string) (service.PluginAccount, error) {
	p, err := t.Account(ctx, agent, plugin, version, grants...)
	if err == nil && agent == "" {
		err = t.model.tx.QueryRowContext(ctx, `SELECT `+sharedAgentCount+` FROM platform_plugin_connections c WHERE c.id=$1 AND c.workspace_id=$2`, p.ID, t.model.workspace).Scan(&p.AgentCount)
	}
	return p, err
}
func (t *pluginTx) SaveAccount(ctx context.Context, p service.PluginAccount, create bool) error {
	if p.AgentID != "" && p.Enabled && p.Validated && service.IsCLIPlugin(p.PluginID) {
		pin := service.PackagePlugin{PluginID: p.PluginID, VersionID: p.PluginVersionID}
		if err := t.model.validateCLISkills(ctx, p.AgentID, nil, pin); err != nil {
			return err
		}
	}
	tools, err := json.Marshal(p.Tools)
	if err != nil {
		return err
	}
	if p.AuthMethod != "none" {
		if err = t.saveAuthorization(ctx, p, create); err != nil {
			return err
		}
	}
	authorization := ""
	if p.AuthMethod != "none" {
		authorization = p.CredentialID()
	}
	args := []any{t.model.workspace, p.ID, p.AgentID, p.PluginID, p.PluginVersionID, p.Name, p.Version, p.Enabled, p.Validated, tools, p.ValidatedAt, p.AuthMethod, authorization, !p.Named}
	if create {
		return t.writePluginConnection(ctx, `INSERT INTO platform_plugin_connections(workspace_id,id,agent_id,plugin_id,plugin_version_id,name,version,enabled,validated,tools,credential,validated_at,auth_method,authorization_id,default_connection)
 VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,$7,$8,$9,$10,''::bytea,$11,$12,NULLIF($13,'')::uuid,$14) ON CONFLICT DO NOTHING`, args...)
	}
	// Revocation belongs to the grant. Retain inventory and validation evidence
	// for each version so reconnecting the same account can restore availability.
	if !p.Enabled && authorization != "" {
		return nil
	}
	return t.writePluginConnection(ctx, `UPDATE platform_plugin_connections SET name=$6,version=$7,enabled=$8,validated=$9,tools=$10,validated_at=$11,auth_method=$12,authorization_id=NULLIF($13,'')::uuid,default_connection=$14,credential=''::bytea
 WHERE workspace_id=$1 AND id=$2 AND agent_id IS NOT DISTINCT FROM NULLIF($3,'')::uuid AND plugin_id=$4 AND plugin_version_id=$5
 AND (authorization_id IS NOT NULL OR version=$7-1)`, args...)
}

func (t *pluginTx) saveAuthorization(ctx context.Context, p service.PluginAccount, create bool) error {
	args := []any{t.model.workspace, p.CredentialID(), p.AgentID, p.PluginID, p.Name, p.Version, p.Enabled,
		p.Validated, p.Credential, p.GrantedScopes, p.ExpiresAt, p.ExternalAccount, p.AuthMethod, p.OAuthAppPin}
	if create || p.ReplacementID != "" {
		target, err := json.Marshal(p.Target)
		if err != nil {
			return err
		}
		if p.ReplacementID != "" && p.AuthorizationID != "" {
			var selected bool
			err := t.model.tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM platform_agent_plugin_connection_settings WHERE authorization_id=$1)`,
				p.AuthorizationID).Scan(&selected)
			if err != nil {
				return err
			}
			if selected || p.Named {
				return service.Fail("plugin_account_identity_changed", 409, "请新建连接并为员工选择新账号")
			}
		}
		return t.writePluginConnection(ctx, `INSERT INTO platform_plugin_authorizations(workspace_id,id,agent_id,plugin_id,name,version,enabled,validated,credential,granted_scopes,expires_at,external_account,auth_method,oauth_app_pin,definition_version_id,auth_target,credential_revision)
 VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,1) ON CONFLICT DO NOTHING`, append(args, p.PluginVersionID, target)...)
	}
	return t.writePluginConnection(ctx, `UPDATE platform_plugin_authorizations SET name=$5,version=$6,enabled=$7,validated=$8,credential=$9,granted_scopes=$10,expires_at=$11,external_account=$12,auth_method=$13,oauth_app_pin=$14,credential_revision=credential_revision+1
 WHERE workspace_id=$1 AND id=$2 AND agent_id IS NOT DISTINCT FROM NULLIF($3,'')::uuid AND plugin_id=$4 AND version=$6-1`, args...)
}

func (t *pluginTx) writePluginConnection(ctx context.Context, query string, args ...any) error {
	result, err := t.model.tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n != 1 {
		return service.Fail("plugin_version_conflict", 409, "连接已更新，请刷新")
	}
	return err
}

func (t *pluginTx) Source(ctx context.Context, a, p string) (service.ConnectionSource, error) {
	var s service.ConnectionSource
	err := t.model.tx.QueryRowContext(ctx, `SELECT source,revision,COALESCE(authorization_id::text,'') FROM platform_agent_plugin_connection_settings WHERE workspace_id=$1 AND agent_id=$2 AND plugin_id=$3`, t.model.workspace, a, p).Scan(&s.Source, &s.Revision, &s.AuthorizationID)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ConnectionSource{Source: "workspace"}, nil
	}
	return s, err
}
func (t *pluginTx) SetSource(ctx context.Context, a, p, actor, source string, expected *int64, grants ...string) (service.ConnectionSource, error) {
	old, e := t.Source(ctx, a, p)
	if e != nil {
		return old, e
	}
	if expected != nil && old.Revision != *expected {
		return old, service.Fail("connection_source_conflict", 409, "账号来源已变更")
	}
	grant := ""
	if len(grants) != 0 {
		grant = grants[0]
	}
	if old.Source == source && old.AuthorizationID == grant {
		return old, nil
	}
	old.Source = source
	old.AuthorizationID = grant
	old.Revision++
	_, e = t.model.tx.ExecContext(ctx, `INSERT INTO platform_agent_plugin_connection_settings(workspace_id,agent_id,plugin_id,source,revision,updated_by,authorization_id) VALUES($1,$2,$3,$4,$5,$6,NULLIF($7,'')::uuid)
 ON CONFLICT(workspace_id,agent_id,plugin_id) DO UPDATE SET source=excluded.source,revision=excluded.revision,updated_by=excluded.updated_by,authorization_id=excluded.authorization_id`, t.model.workspace, a, p, source, old.Revision, actor, grant)
	return old, e
}
func (t *pluginTx) SharedAccounts(ctx context.Context, plugin, version string) ([]service.PluginAccount, error) {
	out := []service.PluginAccount{}
	const group = `COALESCE(c.authorization_id,c.id)`
	rows, e := t.model.tx.QueryContext(ctx, `SELECT DISTINCT ON (`+group+`) `+connectionColumns+`,`+sharedAgentCount+`
 FROM platform_plugin_effective_connections c WHERE c.workspace_id=$1 AND c.agent_id IS NULL
 AND (NULLIF($2,'')::uuid IS NULL OR c.plugin_id=NULLIF($2,'')::uuid)
 AND (NULLIF($3,'')::uuid IS NULL OR c.plugin_version_id=NULLIF($3,'')::uuid)
 ORDER BY `+group+`, (c.plugin_version_id=c.credential_version_id) DESC,c.id`, t.model.workspace, plugin, version)
	if e != nil {
		return nil, e
	}
	defer rows.Close() //nolint:errcheck // Read errors are checked by rows.Err.
	for rows.Next() {
		var count int
		p, e := scanConnection(rows, &count)
		if e != nil {
			return nil, e
		}
		p.AgentCount = count
		out = append(out, p)
	}
	return out, rows.Err()
}

func (t *pluginTx) SharedAuthorization(ctx context.Context, plugin, grant string) (service.PluginAccount, error) {
	var id string
	err := t.model.tx.QueryRowContext(ctx, `SELECT id FROM platform_plugin_authorizations
 WHERE workspace_id=$1 AND plugin_id=$2 AND id=$3 AND agent_id IS NULL FOR UPDATE`, t.model.workspace, plugin, grant).Scan(&id)
	if err != nil {
		return service.PluginAccount{}, workspaceDBError(err)
	}
	return scanConnection(t.model.tx.QueryRowContext(ctx, `SELECT `+connectionColumns+` FROM platform_plugin_effective_connections
 WHERE workspace_id=$1 AND authorization_id=$2 AND agent_id IS NULL
 ORDER BY validated DESC,(plugin_version_id=credential_version_id) DESC,id LIMIT 1`, t.model.workspace, id))
}

func (t *pluginTx) SaveVerifiedCatalog(ctx context.Context, catalog service.VerifiedPluginCatalog) error {
	tools := catalog.Tools
	if tools == nil {
		tools = []service.MCPTool{}
	}
	data, err := json.Marshal(tools)
	if err != nil {
		return err
	}
	grant, err := t.SharedAuthorization(ctx, catalog.PluginID, catalog.AuthorizationID)
	if err != nil {
		return err
	}
	target, err := t.GetVersion(ctx, catalog.PluginID, catalog.VersionID)
	if err != nil {
		return err
	}
	if grant.Version != catalog.Version || grant.CredentialRevision != catalog.CredentialRevision || !grant.Enabled || !grant.Validated || !catalog.Matches(target, grant) {
		return service.Fail("plugin_version_conflict", 409, "探测期间共享授权已变更，请重试")
	}
	_, err = t.model.tx.ExecContext(ctx, `INSERT INTO platform_plugin_connections
 (id,workspace_id,plugin_id,plugin_version_id,name,version,enabled,validated,tools,credential,validated_at,auth_method,authorization_id,default_connection)
 VALUES($1,$2,$3,$4,$5,1,true,true,$6,''::bytea,now(),$7,$8,false)
 ON CONFLICT(authorization_id,plugin_version_id) DO NOTHING`, service.NewID(), t.model.workspace, catalog.PluginID,
		catalog.VersionID, grant.Name, data, grant.AuthMethod, catalog.AuthorizationID)
	return err
}

func (t *pluginTx) saveClient(ctx context.Context, p service.Plugin) error {
	_, e := t.model.tx.ExecContext(ctx, `INSERT INTO platform_plugin_oauth_clients(id,workspace_id,issuer,client_id,client_secret) VALUES($1,NULLIF($2,'')::uuid,$3,$4,$5)`, p.OAuth.ID, t.model.workspace, p.OAuth.Issuer, p.OAuth.ClientID, p.ClientCredential)
	return e
}
func (t *pluginTx) ClientSecret(ctx context.Context, id string) ([]byte, error) {
	var secret []byte
	e := t.model.tx.QueryRowContext(ctx, `SELECT client_secret FROM platform_plugin_oauth_clients WHERE id=$1 AND (workspace_id=$2 OR workspace_id IS NULL)`, id, t.model.workspace).Scan(&secret)
	return secret, workspaceDBError(e)
}
func (t *pluginTx) SaveAttempt(ctx context.Context, a service.OAuthAttempt) error {
	if _, e := t.model.tx.ExecContext(ctx, `DELETE FROM platform_plugin_oauth_attempts WHERE expires_at<now()`); e != nil {
		return e
	}
	_, e := t.model.tx.ExecContext(ctx, `INSERT INTO platform_plugin_oauth_attempts(state_hash,workspace_id,actor_id,session_hash,agent_id,plugin_id,plugin_version_id,account_version,source_revision,name,issuer,verifier,tenant_client_id,github_app_pin,redirect_uri,authorization_id,create_authorization,expires_at) VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,$6,$7,$8,$9,$10,$11,$12,NULLIF($13,'')::uuid,$14,$15,NULLIF($16,'')::uuid,$17,now()+interval '10 minutes')`, a.StateHash, t.model.workspace, a.Actor, a.SessionHash, a.Agent, a.Plugin, a.PluginVersion, a.AccountVersion, a.SourceRevision, a.Name, a.Issuer, a.Verifier, a.TenantClientID, a.GitHubAppPin, a.RedirectURI, a.AuthorizationID, a.CreateAuthorization)
	return e
}
func (t *pluginTx) TakeAttempt(ctx context.Context, state, actor, session string) (service.OAuthAttempt, error) {
	a := service.OAuthAttempt{Workspace: t.model.workspace, StateHash: state, Actor: actor, SessionHash: session}
	e := t.model.tx.QueryRowContext(ctx, `DELETE FROM platform_plugin_oauth_attempts WHERE workspace_id=$1 AND state_hash=$2 AND actor_id=$3 AND session_hash=$4 AND expires_at>now() RETURNING COALESCE(agent_id::text,''),plugin_id,plugin_version_id,account_version,source_revision,name,issuer,verifier,coalesce(tenant_client_id::text,''),github_app_pin,redirect_uri,COALESCE(authorization_id::text,''),create_authorization`, t.model.workspace, state, actor, session).Scan(&a.Agent, &a.Plugin, &a.PluginVersion, &a.AccountVersion, &a.SourceRevision, &a.Name, &a.Issuer, &a.Verifier, &a.TenantClientID, &a.GitHubAppPin, &a.RedirectURI, &a.AuthorizationID, &a.CreateAuthorization)
	return a, workspaceDBError(e)
}
func (t *pluginTx) RefreshAccount(ctx context.Context, p service.PluginAccount) error {
	_, e := t.model.tx.ExecContext(ctx, `UPDATE platform_plugin_authorizations SET credential=$3,credential_revision=credential_revision+1,expires_at=$4,validated=$5,version=$6 WHERE workspace_id=$1 AND id=$2`, t.model.workspace, p.CredentialID(), p.Credential, p.ExpiresAt, p.Validated, p.Version)
	return e
}
func (t *pluginTx) executionAccountReady(ctx context.Context, employee string, plugin service.Plugin) (bool, error) {
	source, err := t.Source(ctx, employee, plugin.ID)
	if err != nil {
		return false, err
	}
	if source.Source == "none" {
		return plugin.AuthType == "none", nil
	}
	owner := ""
	if source.Source == "agent" {
		owner = employee
	}
	account, err := t.Account(ctx, owner, plugin.ID, plugin.VersionID, source.AuthorizationID)
	if errors.Is(err, service.ErrWorkspaceMissing) {
		return plugin.AuthType == "none", nil
	}
	return account.Enabled && (account.Validated || plugin.AuthType == "none"), err
}

// First successful discovery wins, including an empty list. Failed discovery
// leaves no row. Concurrent workers always read back the same inventory.
func (t *pluginTx) SessionTools(ctx context.Context, session, snapshot, version string, discovered []service.MCPTool) ([]service.MCPTool, error) {
	if discovered != nil {
		data, err := json.Marshal(discovered)
		if err != nil {
			return nil, err
		}
		_, err = t.model.tx.ExecContext(ctx, `INSERT INTO manager_session_plugin_tools(session_id,snapshot_id,plugin_version_id,tools)
SELECT id,$3,$4,$5 FROM manager_sessions WHERE workspace_id=$1 AND id=$2 ON CONFLICT DO NOTHING`, t.model.workspace, session, snapshot, version, data)
		if err != nil {
			return nil, err
		}
	}
	var data []byte
	err := t.model.tx.QueryRowContext(ctx, `SELECT t.tools FROM manager_session_plugin_tools t JOIN manager_sessions s ON s.id=t.session_id WHERE s.workspace_id=$1 AND s.id=$2 AND t.snapshot_id=$3 AND t.plugin_version_id=$4`, t.model.workspace, session, snapshot, version).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var tools []service.MCPTool
	err = json.Unmarshal(data, &tools)
	return tools, err
}

func (t *pluginTx) NoteDiscoveredTools(ctx context.Context, pin service.RuntimeAccountPin, tools []service.MCPTool) error {
	data, err := json.Marshal(tools)
	if err != nil {
		return err
	}
	_, err = t.model.tx.ExecContext(ctx, `UPDATE platform_plugin_connections SET tools=$5,validated=true,validated_at=now()
WHERE workspace_id=$1 AND id=$2 AND plugin_version_id=$4 AND enabled
 AND EXISTS(SELECT FROM platform_plugin_effective_connections c WHERE c.workspace_id=$1 AND c.id=$2 AND c.version=$3 AND c.enabled)
 AND (NOT validated OR tools IS DISTINCT FROM $5::jsonb)`, t.model.workspace, pin.ID, pin.Version, pin.PluginVersionID, data)
	return err
}

// reuseUpgradeAccount is called in the same serialized workspace transaction
// that updates the capability pins. It cannot silently replace an existing
// destination grant or use a different identity from the selected old version.
func (t *pluginTx) reuseUpgradeAccount(ctx context.Context, agent string, r service.ResourceUpgrade, target service.Plugin) error {
	receipt := r.Reuse
	source, e := t.Source(ctx, agent, r.ResourceID)
	if e != nil {
		return e
	}
	owner := ""
	if source.Source == "agent" {
		owner = agent
	}
	conflict := func() error {
		return service.Fail("plugin_version_conflict", 409, "升级期间账号已变更，请刷新后重试")
	}
	if owner != receipt.Owner || source.Revision != receipt.SourceRevision || source.AuthorizationID != receipt.SelectedAuthorizationID {
		return conflict()
	}
	_, e = t.Account(ctx, owner, r.ResourceID, r.ToVersionID, source.AuthorizationID)
	if e == nil {
		return conflict()
	}
	if !errors.Is(e, service.ErrWorkspaceMissing) {
		return e
	}
	a, e := t.Account(ctx, owner, r.ResourceID, r.FromVersionID, source.AuthorizationID)
	if e != nil {
		return e
	}
	if a.ID != receipt.AccountID || a.CredentialID() != receipt.CredentialID || a.Version != receipt.Version ||
		a.CredentialRevision != receipt.CredentialRevision || !a.Enabled || !a.Validated {
		return conflict()
	}
	from, e := t.GetVersion(ctx, r.ResourceID, a.CredentialVersionID)
	if e != nil {
		return e
	}
	if !service.CompatiblePluginCredential(from, target, a.AuthMethod) {
		return conflict()
	}
	tools, e := json.Marshal(receipt.Tools)
	if e != nil {
		return e
	}
	_, e = t.model.tx.ExecContext(ctx, `INSERT INTO platform_plugin_connections(workspace_id,id,agent_id,plugin_id,plugin_version_id,name,version,enabled,validated,tools,credential,validated_at,auth_method,authorization_id,default_connection)
 VALUES($1,$2,NULLIF($3,'')::uuid,$4,$5,$6,1,true,true,$7,''::bytea,now(),$8,$9,$10)`, t.model.workspace, service.NewID(), owner, r.ResourceID, r.ToVersionID, a.Name, tools, a.AuthMethod, a.CredentialID(), source.AuthorizationID == "")
	return e
}
