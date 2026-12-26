package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type PackageStore struct{ DB *sql.DB }

func NewPackageStore(db *sql.DB) *PackageStore { return &PackageStore{DB: db} }
func (s *PackageStore) WithWorkspace(ctx context.Context, w string, fn func(service.PackageTx) error) error {
	return (&ModelStore{DB: s.DB}).WithWorkspace(ctx, w, func(t service.ModelTx) error { return fn(&packageTx{model: t.(*modelTx)}) })
}

type packageTx struct {
	model      *modelTx
	scopeFacts *packageScopeFacts
}

func (t *packageTx) Member(ctx context.Context, id string) (service.Member, error) {
	return t.model.Member(ctx, id)
}
func (t *packageTx) Employee(ctx context.Context, id string) error {
	var found string
	e := t.model.tx.QueryRowContext(ctx, `SELECT id FROM platform_agents WHERE workspace_id=$1 AND id=$2`, t.model.workspace, id).Scan(&found)
	return workspaceDBError(e)
}

const packageColumns = `id,COALESCE(agent_id::text,''),COALESCE(source_template_id::text,''),name,description,enabled,version,scope,trigger_scope,conversation_scope,work_scope,created_at,updated_at,COALESCE(assistant_tool_set,''),
 (SELECT snapshot FROM platform_capability_package_versions v WHERE v.workspace_id=platform_capability_packages.workspace_id
 AND v.package_id=platform_capability_packages.id AND v.version<=platform_capability_packages.version ORDER BY v.version DESC LIMIT 1)`

func scanPackage(row scanner) (service.CapabilityPackage, error) {
	var p service.CapabilityPackage
	var scope, triggerScope, conversationScope, workScope, priorSnapshot []byte
	e := row.Scan(&p.ID, &p.AgentID, &p.SourceTemplateID, &p.Name, &p.Description, &p.Enabled, &p.Version, &scope, &triggerScope, &conversationScope, &workScope, &p.CreatedAt, &p.UpdatedAt, &p.AssistantToolSet, &priorSnapshot)
	if e != nil {
		return p, workspaceDBError(e)
	}
	e = json.Unmarshal(scope, &p.Scope)
	if e == nil {
		e = json.Unmarshal(triggerScope, &p.TriggerScope)
	}
	if e == nil && len(conversationScope) > 0 {
		e = json.Unmarshal(conversationScope, &p.ConversationScope)
	}
	if e == nil && len(workScope) > 0 {
		e = json.Unmarshal(workScope, &p.WorkScope)
	}
	if e == nil && len(priorSnapshot) != 0 {
		var old service.CapabilityPackage
		if e = json.Unmarshal(priorSnapshot, &old); e == nil {
			copyChannelPackageIdentity(&p, old)
		}
	}
	return p, e
}

func copyChannelPackageIdentity(target *service.CapabilityPackage, source service.CapabilityPackage) {
	target.ChannelProvider = source.ChannelProvider
	target.ChannelBindingID = source.ChannelBindingID
	target.ChannelIdentityEpoch = source.ChannelIdentityEpoch
	target.ChannelRetired = source.ChannelRetired
}

func (t *packageTx) Get(ctx context.Context, agent, id string) (service.CapabilityPackage, error) {
	p, e := scanPackage(t.model.tx.QueryRowContext(ctx, `SELECT `+packageColumns+` FROM platform_capability_packages WHERE workspace_id=$1 AND id=$2 AND agent_id IS NOT DISTINCT FROM NULLIF($3,'')::uuid`, t.model.workspace, id, agent))
	if e != nil {
		return p, e
	}
	e = t.loadResources(ctx, &p)
	if e == nil {
		e = t.loadXiaohongshuBindings(ctx, &p)
	}
	if e == nil {
		e = t.loadWechatBindings(ctx, &p)
	}
	return p, e
}
func (t *packageTx) List(ctx context.Context, agent string, page, size int) (result []service.CapabilityPackage, count int, resultErr error) {
	out := []service.CapabilityPackage{}
	var total int
	if e := t.model.tx.QueryRowContext(ctx, `SELECT count(*) FROM platform_capability_packages WHERE workspace_id=$1 AND agent_id IS NOT DISTINCT FROM NULLIF($2,'')::uuid`, t.model.workspace, agent).Scan(&total); e != nil {
		return out, 0, e
	}
	rows, e := t.model.tx.QueryContext(ctx, `SELECT `+packageColumns+` FROM platform_capability_packages WHERE workspace_id=$1 AND agent_id IS NOT DISTINCT FROM NULLIF($2,'')::uuid ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4`, t.model.workspace, agent, size, (page-1)*size)
	if e != nil {
		return out, 0, e
	}
	defer func() { resultErr = errors.Join(resultErr, rows.Close()) }()
	for rows.Next() {
		p, e := scanPackage(rows)
		if e != nil {
			return out, 0, e
		}
		out = append(out, p)
	}
	e = rows.Err()
	if e != nil {
		return out, 0, e
	}
	for i := range out {
		if e = t.loadResources(ctx, &out[i]); e != nil {
			return out, 0, e
		}
		if e = t.loadWechatBindings(ctx, &out[i]); e != nil {
			return out, 0, e
		}
		if e = t.loadXiaohongshuBindings(ctx, &out[i]); e != nil {
			return out, 0, e
		}
	}
	return out, total, nil
}
func (t *packageTx) loadResources(ctx context.Context, p *service.CapabilityPackage) (resultErr error) {
	p.Skills = []service.PackageSkill{}
	p.Plugins = []service.PackagePlugin{}
	skillRows, e := t.model.tx.QueryContext(ctx, `SELECT b.skill_id,b.version_id FROM platform_capability_package_skills b WHERE b.workspace_id=$1 AND b.package_id=$2 ORDER BY b.skill_id`, t.model.workspace, p.ID)
	if e != nil {
		return e
	}
	defer func() { resultErr = errors.Join(resultErr, skillRows.Close()) }()
	for skillRows.Next() {
		var r service.PackageSkill
		if e = skillRows.Scan(&r.SkillID, &r.VersionID); e != nil {
			return e
		}
		p.Skills = append(p.Skills, r)
	}
	e = skillRows.Err()
	if e != nil {
		return e
	}
	rows, e := t.model.tx.QueryContext(ctx, `SELECT b.plugin_id,b.version_id,b.tool_grants FROM platform_capability_package_plugins b WHERE b.workspace_id=$1 AND b.package_id=$2 ORDER BY b.plugin_id`, t.model.workspace, p.ID)
	if e != nil {
		return e
	}
	defer rows.Close() //nolint:errcheck // Iteration errors checked below.
	for rows.Next() {
		var r service.PackagePlugin
		var data []byte
		if e = rows.Scan(&r.PluginID, &r.VersionID, &data); e != nil {
			return e
		}
		if data != nil {
			if e = json.Unmarshal(data, &r.ToolGrants); e != nil {
				return e
			}
		}
		p.Plugins = append(p.Plugins, r)
	}
	return rows.Err()
}
func (t *packageTx) ValidateSkill(ctx context.Context, r service.PackageSkill) (service.PackageResource, error) {
	var out service.PackageResource
	e := t.model.tx.QueryRowContext(ctx, `SELECT s.enabled, NOT s.listed, s.current_version_id FROM platform_skills s JOIN platform_skill_versions v ON v.skill_id=s.id WHERE (s.workspace_id=$1 OR s.workspace_id IS NULL) AND s.archived_at IS NULL AND s.id=$2 AND v.id=coalesce(nullif($3,'')::uuid,s.current_version_id) FOR SHARE OF s`, t.model.workspace, r.SkillID, r.VersionID).Scan(&out.Enabled, &out.Unlisted, &out.CurrentVersionID)
	if errors.Is(e, sql.ErrNoRows) {
		return out, service.Fail("skill_unavailable", 409, "技能版本不存在或不属于当前工作区")
	}
	return out, e
}
func (t *packageTx) ValidatePlugin(ctx context.Context, r service.PackagePlugin) (service.PackageResource, error) {
	var out service.PackageResource
	e := t.model.tx.QueryRowContext(ctx, `SELECT p.enabled, NOT p.listed, p.current_version_id FROM platform_plugins p JOIN platform_plugin_versions v ON v.plugin_id=p.id WHERE (p.workspace_id=$1 OR p.workspace_id IS NULL) AND p.archived_at IS NULL AND p.id=$2 AND v.distribution='manual' AND v.id=coalesce(nullif($3,'')::uuid,p.current_version_id) FOR SHARE OF p`, t.model.workspace, r.PluginID, r.VersionID).Scan(&out.Enabled, &out.Unlisted, &out.CurrentVersionID)
	if errors.Is(e, sql.ErrNoRows) {
		return out, service.Fail("plugin_unavailable", 409, "插件版本不存在或不属于当前工作区")
	}
	return out, e
}
func (t *packageTx) Save(ctx context.Context, p service.CapabilityPackage, create bool) error {
	if p.TriggerScope.Mode == "" {
		if len(p.TriggerScope.AllowTriggerIDs) > 0 || len(p.TriggerScope.DenyTriggerIDs) > 0 {
			return service.Fail("invalid_package_trigger_scope", 400, "触发器范围缺少模式")
		}
		enabled := p.TriggerScope.Enabled
		p.TriggerScope = service.DefaultPackageTriggerScope()
		p.TriggerScope.Enabled = enabled
	}
	scope, e := json.Marshal(p.Scope)
	if e != nil {
		return e
	}
	triggerScope, e := json.Marshal(p.TriggerScope)
	if e != nil {
		return e
	}
	conversationScope, e := json.Marshal(p.ConversationScope)
	if e != nil {
		return e
	}
	workScope, e := json.Marshal(p.WorkScope)
	if e != nil {
		return e
	}
	args := []any{p.ID, t.model.workspace, p.AgentID, p.SourceTemplateID, p.Name, p.Description, p.Enabled, p.Version, scope, triggerScope, conversationScope, workScope, p.AssistantToolSet}
	if create {
		_, e = t.model.tx.ExecContext(ctx, `INSERT INTO platform_capability_packages(id,workspace_id,agent_id,source_template_id,name,description,enabled,version,scope,trigger_scope,conversation_scope,work_scope,assistant_tool_set) VALUES($1,$2,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5,$6,$7,$8,$9,$10,NULLIF($11::jsonb,'null'::jsonb),NULLIF($12::jsonb,'null'::jsonb),NULLIF($13,''))`, args...)
	} else {
		var result sql.Result
		result, e = t.model.tx.ExecContext(ctx, `UPDATE platform_capability_packages SET name=$5,description=$6,enabled=$7,version=$8,scope=$9,trigger_scope=$10,conversation_scope=NULLIF($11::jsonb,'null'::jsonb),work_scope=NULLIF($12::jsonb,'null'::jsonb),updated_at=now() WHERE id=$1 AND workspace_id=$2 AND agent_id IS NOT DISTINCT FROM NULLIF($3,'')::uuid AND source_template_id IS NOT DISTINCT FROM NULLIF($4,'')::uuid AND version=$8-1`, args[:12]...)
		if e == nil {
			var n int64
			n, e = result.RowsAffected()
			if e == nil && n != 1 {
				return service.Fail("package_version_conflict", 409, "能力包已更新，请刷新后重试")
			}
		}
	}
	if e != nil {
		return fmt.Errorf("save capability package: %w", e)
	}
	if e = t.saveResources(ctx, p); e != nil {
		return e
	}
	if p.Enabled && len(p.Skills)+len(p.Plugins) > 0 {
		if e = t.model.validateCLISkills(ctx, p.AgentID, []string{p.ID}, service.PackagePlugin{}); e != nil {
			return e
		}
	}
	if e = t.persistXiaohongshuBinding(ctx, p); e != nil {
		return e
	}
	if e = t.saveWechatBindings(ctx, p); e != nil {
		return e
	}
	return t.recordVersion(ctx, p.AgentID, p.ID, &p)
}

func (t *packageTx) recordVersion(ctx context.Context, agent, id string, write *service.CapabilityPackage) error {
	current, e := t.Get(ctx, agent, id)
	if e != nil {
		return e
	}
	if write != nil {
		copyChannelPackageIdentity(&current, *write)
	}
	snapshot, e := json.Marshal(current)
	if e != nil {
		return e
	}
	_, e = t.model.tx.ExecContext(ctx, `INSERT INTO platform_capability_package_versions(workspace_id,package_id,version,snapshot) VALUES($1,$2,$3,$4)`, t.model.workspace, current.ID, current.Version, snapshot)
	return e
}
func (t *packageTx) saveResources(ctx context.Context, p service.CapabilityPackage) error {
	// Resolve before replacing links so editing the last package preserves its pin.
	for i, r := range p.Skills {
		version, err := t.bindingVersion(ctx, p.AgentID, "skill", r.SkillID)
		if err != nil {
			return err
		}
		p.Skills[i].VersionID = version
	}
	for i, r := range p.Plugins {
		if p.ChannelProvider != "" && r.VersionID != "" {
			continue // Managed links retain the version selected with their own binding.
		}
		version, err := t.bindingVersion(ctx, p.AgentID, "plugin", r.PluginID)
		if err != nil {
			return err
		}
		p.Plugins[i].VersionID = version
	}
	for _, table := range []string{"platform_capability_package_skills", "platform_capability_package_plugins"} {
		if _, e := t.model.tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE workspace_id=$1 AND package_id=$2`, t.model.workspace, p.ID); e != nil {
			return e
		}
	}
	for _, r := range p.Skills {
		if _, e := t.model.tx.ExecContext(ctx, `INSERT INTO platform_capability_package_skills(workspace_id,package_id,skill_id,version_id) VALUES($1,$2,$3,$4)`, t.model.workspace, p.ID, r.SkillID, r.VersionID); e != nil {
			return e
		}
	}
	for _, r := range p.Plugins {
		var grants []byte
		if r.ToolGrants != nil {
			var err error
			grants, err = json.Marshal(*r.ToolGrants)
			if err != nil {
				return err
			}
		}
		if _, e := t.model.tx.ExecContext(ctx, `INSERT INTO platform_capability_package_plugins(workspace_id,package_id,plugin_id,version_id,tool_grants) VALUES($1,$2,$3,$4,$5)`, t.model.workspace, p.ID, r.PluginID, r.VersionID, grants); e != nil {
			return e
		}
	}
	return nil
}

func (t *packageTx) ValidateTrigger(ctx context.Context, agent, id string) error {
	var exists bool
	err := t.model.tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM manager_triggers WHERE id=$1 AND workspace_id=$2 AND agent_id=$3)`, id, t.model.workspace, agent).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return service.Fail("package_trigger_unavailable", 409, "触发器不属于当前员工")
	}
	return nil
}

func (t *packageTx) bindingVersion(ctx context.Context, agent, kind, id string) (string, error) {
	var version string
	scope := ""
	if kind == "plugin" {
		scope = standalonePluginPackage("pkg")
	}
	query := `SELECT COALESCE((SELECT b.version_id FROM platform_capability_package_` + kind + `s b
JOIN platform_capability_packages pkg ON pkg.id=b.package_id WHERE b.workspace_id=$1 AND pkg.agent_id=NULLIF($2,'')::uuid AND b.` + kind + `_id=r.id` + scope + ` LIMIT 1),r.current_version_id)
FROM platform_` + kind + `s r WHERE (r.workspace_id=$1 OR r.workspace_id IS NULL) AND r.id=$3`
	err := t.model.tx.QueryRowContext(ctx, query, t.model.workspace, agent, id).Scan(&version)
	return version, workspaceDBError(err)
}

// The immutable package snapshot is the source of truth for channel identity.
// Generic upgrades and manual package edits must not inherit a bot's version.
func standalonePluginPackage(alias string) string {
	return ` AND COALESCE((SELECT v.snapshot->>'channel_provider'
 FROM platform_capability_package_versions v WHERE v.workspace_id=` + alias + `.workspace_id
 AND v.package_id=` + alias + `.id AND v.version<=` + alias + `.version ORDER BY v.version DESC LIMIT 1),'')=''`
}

func (t *packageTx) Upgrade(ctx context.Context, agent string, r service.ResourceUpgrade) error {
	if r.PackageID != "" {
		return t.upgradeChannelPlugin(ctx, agent, r)
	}
	kind := r.Kind // validated by the service
	selected, err := t.bindingVersion(ctx, agent, kind, r.ResourceID)
	if err != nil {
		return err
	}
	var state service.PackageResource
	if kind == "skill" {
		state, err = t.ValidateSkill(ctx, service.PackageSkill{SkillID: r.ResourceID})
	} else {
		state, err = t.ValidatePlugin(ctx, service.PackagePlugin{PluginID: r.ResourceID})
	}
	if err != nil {
		return err
	}
	if !state.Enabled || state.CurrentVersionID != r.ToVersionID || (selected != r.FromVersionID && selected != r.ToVersionID) {
		return service.Fail("capability_version_conflict", 409, "资源版本已变更，请刷新后再升级")
	}
	ids, err := t.updateUpgradedPackageLinks(ctx, agent, kind, r.ResourceID, r.ToVersionID)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return service.Fail("resource_unbound", 409, "该员工尚未使用此资源")
	}
	if selected == r.ToVersionID {
		return t.verifyAlreadyUpgradedAuthorization(ctx, agent, r)
	}
	if err = t.model.validateCLISkills(ctx, agent, ids, service.PackagePlugin{}); err != nil {
		return err
	}
	if kind == "plugin" {
		if err = t.finalizePluginUpgrade(ctx, agent, r); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if _, err = t.model.tx.ExecContext(ctx, `UPDATE platform_capability_packages SET version=version+1,updated_at=now() WHERE id=$1 AND agent_id=$2 AND workspace_id=$3`, id, agent, t.model.workspace); err != nil {
			return err
		}
		if err = t.recordVersion(ctx, agent, id, nil); err != nil {
			return err
		}
	}
	return nil
}

func (t *packageTx) updateUpgradedPackageLinks(ctx context.Context, agent, kind, resourceID, toVersionID string) ([]string, error) {
	links := "platform_capability_package_" + kind + "s"
	scope := ""
	if kind == "plugin" {
		scope = standalonePluginPackage("p")
	}
	rows, err := t.model.tx.QueryContext(ctx, `UPDATE `+links+` b SET version_id=$4 FROM platform_capability_packages p
WHERE b.package_id=p.id AND p.workspace_id=$1 AND p.agent_id=$2 AND b.`+kind+`_id=$3`+scope+` RETURNING p.id`, t.model.workspace, agent, resourceID, toVersionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // Iteration errors are checked below.
	var ids []string
	for rows.Next() {
		var id string
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (t *packageTx) verifyAlreadyUpgradedAuthorization(ctx context.Context, agent string, r service.ResourceUpgrade) error {
	if r.AuthorizationID == "" {
		return nil
	}
	connection, err := (&pluginTx{model: t.model}).Source(ctx, agent, r.ResourceID)
	if err != nil {
		return err
	}
	if connection.AuthorizationID != r.AuthorizationID {
		return service.Fail("capability_version_conflict", 409, "版本已升级，请重新选择员工账号")
	}
	return nil
}

func (t *packageTx) finalizePluginUpgrade(ctx context.Context, agent string, r service.ResourceUpgrade) error {
	if !service.IsCLIPlugin(r.ResourceID) {
		if err := t.preservePluginToolScope(ctx, agent, r); err != nil {
			return err
		}
	}
	plugins := &pluginTx{model: t.model}
	p, err := plugins.GetVersion(ctx, r.ResourceID, r.ToVersionID)
	if err != nil {
		return err
	}
	if r.Reuse != nil {
		if err = plugins.reuseUpgradeAccount(ctx, agent, r, p); err != nil {
			return err
		}
	}
	if r.AuthorizationID != "" {
		if r.VerifiedCatalog != nil {
			if err = plugins.SaveVerifiedCatalog(ctx, *r.VerifiedCatalog); err != nil {
				return err
			}
		}
		account, err := plugins.Account(ctx, "", r.ResourceID, r.ToVersionID, r.AuthorizationID)
		if err != nil && !errors.Is(err, service.ErrWorkspaceMissing) {
			return err
		}
		if !account.Enabled || !account.Validated {
			return service.Fail("plugin_account_required", 409, "请先验证指定的共享授权")
		}
		if _, err = plugins.SetSource(ctx, agent, r.ResourceID, r.Actor, "workspace", nil, account.AuthorizationID); err != nil {
			return err
		}
	}
	ready, err := plugins.executionAccountReady(ctx, agent, p)
	if err != nil {
		return err
	}
	if !ready {
		return service.Fail("plugin_account_required", 409, "请先为新版本连接可用账号，再升级")
	}
	return nil
}

// Legacy packages allowed the discovered inventory of their old version. An
// explicit version upgrade carries those names and schemas forward.
func (t *packageTx) preservePluginToolScope(ctx context.Context, agent string, upgrade service.ResourceUpgrade) error {
	_, err := t.model.tx.ExecContext(ctx, `UPDATE platform_capability_package_plugins b
 SET tool_grants=COALESCE((
 SELECT jsonb_agg(jsonb_build_object('name',tool->>'name','schema_digest',tool->>'schema_digest'))
 FROM platform_plugin_connections c
 LEFT JOIN platform_agent_plugin_connection_settings s ON s.workspace_id=c.workspace_id AND s.agent_id=$2 AND s.plugin_id=c.plugin_id
 CROSS JOIN LATERAL jsonb_array_elements(c.tools) tool
 WHERE c.workspace_id=$1 AND c.plugin_id=$3 AND c.plugin_version_id=$4 AND COALESCE(s.source,'workspace')<>'none'
 AND c.agent_id IS NOT DISTINCT FROM platform_plugin_connection_owner($1,$2,$3)
 AND ((s.authorization_id IS NULL AND c.default_connection) OR s.authorization_id=c.authorization_id)
 AND tool->>'name' <> '' AND tool->>'schema_digest' <> ''
 ),'[]'::jsonb)
 FROM platform_capability_packages p
 WHERE p.workspace_id=$1 AND p.agent_id=$2 AND p.id=b.package_id AND b.plugin_id=$3
 AND b.version_id=$5 AND b.tool_grants IS NULL`+standalonePluginPackage("p"), t.model.workspace, agent, upgrade.ResourceID, upgrade.FromVersionID, upgrade.ToVersionID)
	return err
}
