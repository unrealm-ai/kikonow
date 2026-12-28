package service

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"time"
)

// ExecutionCapabilities contains immutable resource pins and no credentials.
// Package provenance is retained for intersection with current authorization.
type ExecutionCapabilities struct {
	DefaultPlugins []DefaultPluginPin    `json:"default_plugins,omitempty"`
	ID             string                `json:"id"`
	Packages       []CapabilityPackage   `json:"packages"`
	Accounts       []RuntimeAccountPin   `json:"accounts"`
	ProjectScope   *ProjectCapabilityPin `json:"project_scope,omitempty"`
}

type DefaultPluginPin struct {
	PluginID  string    `json:"plugin_id"`
	VersionID string    `json:"version_id"`
	Handler   string    `json:"handler_key"`
	Tools     []MCPTool `json:"tools"`
}

func (c *ExecutionCapabilities) ForPlugin(id string) *ExecutionCapabilities {
	if c == nil {
		return nil
	}
	out := &ExecutionCapabilities{ID: c.ID, Packages: []CapabilityPackage{}, Accounts: []RuntimeAccountPin{}}
	for _, p := range c.Packages {
		p.Skills = nil
		plugins := []PackagePlugin{}
		for _, pin := range p.Plugins {
			if pin.PluginID == id {
				plugins = append(plugins, pin)
			}
		}
		p.Plugins = plugins
		if !IsWechatDraftPlugin(id) {
			p.WechatBindingIDs = nil
		}
		if len(plugins) > 0 || len(p.WechatBindingIDs) > 0 {
			out.Packages = append(out.Packages, p)
		}
	}
	for _, a := range c.Accounts {
		if a.PluginID == id {
			out.Accounts = append(out.Accounts, a)
		}
	}
	if c.ProjectScope != nil {
		scope := *c.ProjectScope
		scope.Plugins = []ProjectPluginPin{}
		for _, pin := range c.ProjectScope.Plugins {
			if pin.PluginID == id {
				scope.Plugins = append(scope.Plugins, pin)
			}
		}
		out.ProjectScope = &scope
	}
	return out
}

// PluginForAccount identifies only accounts admitted into this execution snapshot.
func (c *ExecutionCapabilities) PluginForAccount(id string) string {
	for _, pin := range c.Accounts {
		if pin.ID == id {
			return pin.PluginID
		}
	}
	for _, p := range c.Packages {
		if slices.Contains(p.WechatBindingIDs, id) {
			return CatalogID("plugin", WechatDraftKey)
		}
	}
	return ""
}

type RuntimeAccountPin struct {
	ChannelDefault   bool   `json:"channel_default,omitempty"`
	ChannelBindingID string `json:"channel_binding_id,omitempty"`
	Source           string `json:"source,omitempty"`
	SourceRevision   int64  `json:"source_revision,omitempty"`
	AuthorizationID  string `json:"authorization_id,omitempty"`
	PluginID         string `json:"plugin_id"`
	ID               string `json:"id"`
	Version          int64  `json:"version"`
	PluginVersionID  string `json:"plugin_version_id"`
}
type RuntimeSkill struct {
	SkillID     string `json:"skill_id"`
	VersionID   string `json:"version_id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Scope       string `json:"scope"`
}
type RuntimePlugin struct {
	ChannelBindingID string `json:"-"`
	cli              *CLIDefinition
	cliSecret        string
	catalogValidated bool
	SourceRevision   int64             `json:"-"`
	Source           string            `json:"source,omitempty"`
	PluginID         string            `json:"plugin_id"`
	VersionID        string            `json:"version_id"`
	AccountID        string            `json:"account_id"`
	AccountVersion   int64             `json:"account_version"`
	Endpoint         string            `json:"endpoint"`
	Headers          map[string]string `json:"headers"`
	Tools            []MCPTool         `json:"tools"`
}

// MCP annotations describe the provider's advertised behavior, not permission.
// The official GitHub readonly transport is also known for already cached catalogues.
func (p RuntimePlugin) ReadOnlyTool(name string) bool {
	if p.PluginID == CatalogID("plugin", "github") && p.Endpoint == githubReadonlyEndpoint {
		return !IsGitHubWriteTool(name)
	}
	for _, tool := range p.Tools {
		if tool.Name == name {
			return tool.ReadOnly
		}
	}
	return false
}

// MCPNotDispatched wraps failures during connection setup, before tools/call.
type MCPNotDispatched struct{ Cause error }

func (e *MCPNotDispatched) Error() string { return e.Cause.Error() }
func (e *MCPNotDispatched) Unwrap() error { return e.Cause }

type RuntimeService struct {
	Channels *ChannelService
	Packages *PackageService
	Skills   *SkillService
	Plugins  *PluginService
	Projects ProjectRuntimeStore
}

type RuntimePackageSummary struct {
	Name        string
	Description string
}

type RuntimeResources struct {
	CLIAccounts      []RuntimeAccountPin     `json:"-"`
	Skills           []RuntimeSkill          `json:"skills"`
	Plugins          []RuntimePlugin         `json:"plugins"`
	Problems         []string                `json:"problems"`
	PackageSummaries []RuntimePackageSummary `json:"-"`
}

// Effective intersects each original package with that same package's current
// grant. It never flattens caller scopes across packages or adds new resources.
func (s *RuntimeService) Effective(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities) ([]CapabilityPackage, error) {
	packs, _, err := s.effectiveResources(ctx, w, actor, employee, snapshot)
	return packs, err
}

func (s *RuntimeService) effectiveResources(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities) ([]CapabilityPackage, []string, error) {
	packs, err := s.effectivePackages(ctx, w, actor, employee, snapshot, false)
	if err != nil {
		return nil, nil, err
	}
	problems, err := s.attachCLI(ctx, w, actor, employee, snapshot, packs)
	return packs, problems, err
}

func (s *RuntimeService) effectivePackages(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, live bool) ([]CapabilityPackage, error) {
	if snapshot != nil && snapshot.ProjectScope != nil {
		// Project-scoped execution preserves only employee skill packages; plugin
		// authorization is always live-revalidated against platform_projects.
		out := make([]CapabilityPackage, 0, len(snapshot.Packages))
		for _, pack := range snapshot.Packages {
			pack.Plugins = nil
			pack.WechatBindingIDs = nil
			pack.XiaohongshuBindingIDs = nil
			out = append(out, pack)
		}
		return out, nil
	}
	if !live && (admittedChatInput(ctx) != "" || admittedTaskInput(ctx) != "") && snapshot != nil {
		// Manager already selected the execution-specific pins at admission.
		// Resource transactions still validate the active input and the exact
		// resource/credential, without recomputing package defaults.
		return slices.Clone(snapshot.Packages), nil
	}
	out := []CapabilityPackage{}
	_, group := WebGroupExecutionFrom(ctx)
	_, space := TaskSpaceExecutionFrom(ctx)
	_, trigger := TriggerExecutionFrom(ctx)
	if _, channel := ChannelExecutionFrom(ctx); channel || group || space || trigger {
		if s.Packages == nil || s.Packages.Store == nil {
			return nil, Fail("channel_execution_forbidden", 403, "渠道运行身份不可验证")
		}
		if err := s.Packages.Store.WithWorkspace(ctx, w, func(t PackageTx) error {
			return authorizeRuntime(ctx, t, actor, employee, func() error {
				if group || space {
					return packageAuthorize(ctx, t, actor, false)
				}
				return Fail("channel_execution_forbidden", 403, "渠道身份缺失")
			})
		}); err != nil {
			return nil, err
		}
	}
	if snapshot == nil {
		return out, nil
	}
	for _, old := range snapshot.Packages {
		current, allowed, err := s.Packages.runtimePackageGrant(ctx, w, actor, employee, old)
		if errors.Is(err, ErrWorkspaceMissing) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !allowed {
			continue
		}
		p := old
		p.Skills = []PackageSkill{}
		p.Plugins = []PackagePlugin{}
		p.WechatBindingIDs = nil
		for _, id := range old.WechatBindingIDs {
			if slices.Contains(current.WechatBindingIDs, id) {
				p.WechatBindingIDs = append(p.WechatBindingIDs, id)
			}
		}
		p.XiaohongshuBindingIDs = nil
		for _, binding := range old.XiaohongshuBindingIDs {
			if slices.Contains(current.XiaohongshuBindingIDs, binding) {
				p.XiaohongshuBindingIDs = append(p.XiaohongshuBindingIDs, binding)
			}
		}
		for _, skill := range old.Skills {
			for _, live := range current.Skills {
				if live.SkillID == skill.SkillID {
					p.Skills = append(p.Skills, skill)
					break
				}
			}
		}
		for _, plugin := range old.Plugins {
			for _, live := range current.Plugins {
				if live.PluginID == plugin.PluginID && (!IsCLIPlugin(plugin.PluginID) || live.VersionID == plugin.VersionID) {
					plugin.ToolGrants = intersectPluginGrants(plugin.ToolGrants, live.ToolGrants)
					p.Plugins = append(p.Plugins, plugin)
					break
				}
			}
		}
		out = append(out, p)
	}
	return out, nil
}

func (s *RuntimeService) Resolve(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, session string, probe bool) (RuntimeResources, error) {
	return s.resolve(ctx, w, actor, employee, snapshot, session, probe, false, false)
}

// ResolveCatalog reuses a validated connector's persisted tools for display.
// It does not retrieve standalone connector credentials.
func (s *RuntimeService) ResolveCatalog(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, session string) (RuntimeResources, error) {
	return s.resolve(ctx, w, actor, employee, snapshot, session, true, true, true)
}

// ResolveInvocation uses the saved catalogue where valid but retrieves real
// credentials for the trusted relay. Never expose this result to the Engine.
func (s *RuntimeService) ResolveInvocation(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, session string) (RuntimeResources, error) {
	return s.resolve(ctx, w, actor, employee, snapshot, session, true, true, false)
}

func (s *RuntimeService) resolve(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, session string, probe, preferSaved, catalogOnly bool) (RuntimeResources, error) {
	packs, problems, err := s.effectiveResources(ctx, w, actor, employee, snapshot)
	if err != nil {
		return RuntimeResources{}, err
	}
	out, probed, err := s.resolveResources(ctx, w, actor, employee, snapshot, session, packs, probe, preferSaved, catalogOnly)
	if err != nil {
		return out, err
	}
	if probed {
		// Re-evaluate package provenance as well as resources after discovery.
		// A shared tool can remain usable after revocation of one of its packages.
		packs, problems, err = s.effectiveResources(ctx, w, actor, employee, snapshot)
		if err != nil {
			return RuntimeResources{}, err
		}
		current, _, e := s.resolveResources(ctx, w, actor, employee, snapshot, session, packs, false, preferSaved, catalogOnly)
		if e != nil {
			return RuntimeResources{}, e
		}
		out = intersectRuntime(out, current)
	}
	out.Problems = append(out.Problems, problems...)
	for _, pack := range packs {
		if out.hasPackageResource(pack) {
			out.PackageSummaries = append(out.PackageSummaries, RuntimePackageSummary{Name: pack.Name, Description: pack.Description})
		}
	}
	return out, nil
}

func (r RuntimeResources) hasPackageResource(pack CapabilityPackage) bool {
	for _, skill := range r.Skills {
		if slices.Contains(pack.Skills, PackageSkill{SkillID: skill.SkillID, VersionID: skill.VersionID}) {
			return true
		}
	}
	for _, plugin := range r.Plugins {
		if IsWechatDraftPlugin(plugin.PluginID) && slices.Contains(pack.WechatBindingIDs, plugin.AccountID) {
			return true
		}
		for _, pin := range pack.Plugins {
			if plugin.PluginID != pin.PluginID || plugin.VersionID != pin.VersionID {
				continue
			}
			return true
		}
	}
	return false
}

func runtimePluginPins(packs []CapabilityPackage, snapshot *ExecutionCapabilities) map[string]PackagePlugin {
	plugins := map[string]PackagePlugin{}
	if snapshot != nil && snapshot.ProjectScope != nil {
		for _, pin := range snapshot.ProjectScope.Plugins {
			plugins[pin.PluginID+":"+pin.VersionID] = PackagePlugin{
				PluginID:   pin.PluginID,
				VersionID:  pin.VersionID,
				ToolGrants: pin.ToolGrants,
			}
		}
		return plugins
	}
	for _, pack := range packs {
		for _, pin := range pack.Plugins {
			if pack.ChannelProvider == "feishu" && IsFeishuBusinessPlugin(pin.PluginID) {
				continue // Legacy channel tools have been retired; standalone grants are separate.
			}
			key := pin.PluginID + ":" + pin.VersionID
			if existing, ok := plugins[key]; ok {
				pin.ToolGrants = unionPluginGrants(existing.ToolGrants, pin.ToolGrants)
			}
			plugins[key] = pin
		}
	}
	// Channel defaults are admitted as exact bot pins, not as synthetic or
	// persisted capability packages. A standalone grant stays separate.
	if snapshot != nil {
		for _, a := range snapshot.Accounts {
			if a.ChannelDefault && a.Source == ChannelPluginSource && !IsManagedChannelCLIPlugin(a.PluginID) {
				plugins[a.PluginID+":"+a.PluginVersionID] = PackagePlugin{PluginID: a.PluginID, VersionID: a.PluginVersionID}
			}
		}
	}
	return plugins
}

// A nil grant records a legacy whole-plugin selection. Explicit empty grants
// survive snapshots and never fall back to the full discovered catalogue.
func intersectPluginGrants(old, current *[]PluginToolGrant) *[]PluginToolGrant {
	if old == nil {
		return current
	}
	if current == nil {
		return old
	}
	grants := []PluginToolGrant{}
	for _, grant := range *old {
		if slices.Contains(*current, grant) {
			grants = append(grants, grant)
		}
	}
	return &grants
}

func unionPluginGrants(first, second *[]PluginToolGrant) *[]PluginToolGrant {
	if first == nil || second == nil {
		return nil
	}
	grants := slices.Clone(*first)
	for _, grant := range *second {
		if !slices.Contains(grants, grant) {
			grants = append(grants, grant)
		}
	}
	return &grants
}

func authorizedPluginTools(tools []MCPTool, grants *[]PluginToolGrant) []MCPTool {
	if grants == nil {
		return tools
	}
	allowed := []MCPTool{}
	for _, tool := range tools {
		if slices.Contains(*grants, PluginToolGrant{Name: tool.Name, SchemaDigest: tool.SchemaDigest}) {
			allowed = append(allowed, tool)
		}
	}
	return allowed
}

func (s *RuntimeService) resolveResources(ctx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, session string, packs []CapabilityPackage, probe, preferSaved, catalogOnly bool) (RuntimeResources, bool, error) {
	out := RuntimeResources{Skills: []RuntimeSkill{}, Plugins: []RuntimePlugin{}, Problems: []string{}}
	probed := false
	probeCtx, cancel := context.WithTimeout(ctx, 18*time.Second)
	defer cancel()
	skills, err := collectPackageSkills(packs)
	if err != nil {
		return out, false, err
	}
	var liveProjectPerms *ProjectPermissions
	var plugins map[string]PackagePlugin
	if snapshot != nil && snapshot.ProjectScope != nil {
		var projectProblems []string
		var blocked bool
		plugins, liveProjectPerms, projectProblems, blocked, err = s.liveProjectPluginPins(ctx, w, employee, snapshot.ProjectScope)
		if err != nil {
			return out, false, err
		}
		out.Problems = append(out.Problems, projectProblems...)
		if blocked {
			return out, false, nil
		}
	} else {
		plugins = runtimePluginPins(packs, snapshot)
	}
	resolvedSkills, skillProblems, err := s.resolveRuntimeSkills(ctx, w, actor, skills)
	if err != nil {
		return out, false, err
	}
	out.Skills = resolvedSkills
	out.Problems = append(out.Problems, skillProblems...)
	ids := make([]string, 0, len(plugins))
	for id := range plugins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p, err := s.resolveRuntimePlugin(ctx, probeCtx, w, actor, employee, snapshot, session, plugins[id], liveProjectPerms, probe, preferSaved, catalogOnly, &out)
		if err != nil {
			return out, false, err
		}
		if p {
			probed = true
		}
	}
	if snapshot != nil && snapshot.ProjectScope != nil {
		return out, probed, nil
	}
	res, err := s.addRuntimeWechat(ctx, w, actor, employee, packs, out)
	return res, probed, err
}

func collectPackageSkills(packs []CapabilityPackage) (map[string]PackageSkill, error) {
	skills := map[string]PackageSkill{}
	for _, pack := range packs {
		for _, pin := range pack.Skills {
			if old, ok := skills[pin.SkillID]; ok && old.VersionID != pin.VersionID {
				return nil, Fail("capability_version_conflict", 422, "同一技能绑定了不同版本")
			}
			skills[pin.SkillID] = pin
		}
	}
	return skills, nil
}

func (s *RuntimeService) resolveRuntimeSkills(ctx context.Context, w, actor string, skills map[string]PackageSkill) ([]RuntimeSkill, []string, error) {
	ids := make([]string, 0, len(skills))
	for id := range skills {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	resolved := make([]RuntimeSkill, 0, len(ids))
	problems := []string{}
	names := map[string]string{}
	for _, id := range ids {
		v, e := s.Skills.RuntimeSkill(ctx, w, actor, skills[id])
		if e != nil {
			if !runtimeUnavailable(e) {
				return nil, nil, e
			}
			problems = append(problems, "skill_unavailable:"+id)
			continue
		}
		if other := names[v.Name]; other != "" && other != id {
			return nil, nil, Fail("skill_name_conflict", 422, "获准技能名称重复，请调整能力包")
		}
		names[v.Name] = id
		resolved = append(resolved, v)
	}
	return resolved, problems, nil
}

func (s *RuntimeService) resolveRuntimePlugin(ctx, probeCtx context.Context, w, actor, employee string, snapshot *ExecutionCapabilities, session string, pin PackagePlugin, liveProjectPerms *ProjectPermissions, probe, preferSaved, catalogOnly bool, out *RuntimeResources) (bool, error) {
	var account RuntimeAccountPin
	if snapshot != nil {
		for _, a := range snapshot.Accounts {
			if a.Source == ChannelPluginSource && IsManagedChannelCLIPlugin(a.PluginID) {
				continue // A bot CLI pin must not shadow an independently authorized MCP.
			}
			if a.PluginID == pin.PluginID && a.PluginVersionID == pin.VersionID {
				account = a
				break
			}
		}
	}
	if def := cliCatalog()[pin.PluginID]; def != nil {
		if def.Auth.Type != "none" && account.ID != "" {
			out.CLIAccounts = append(out.CLIAccounts, account)
		}
		return false, nil
	}
	if account.ID == "" {
		out.Problems = append(out.Problems, "plugin_authorization_missing:"+pin.PluginID)
		return false, nil
	}
	if account.Source == ChannelPluginSource {
		v, e := s.channelPluginTools(probeCtx, w, actor, employee, session, snapshot.ID, account, probe, preferSaved)
		if e != nil {
			out.Problems = append(out.Problems, "plugin_probe_failed:"+pin.PluginID)
		} else if len(v.Tools) > 0 {
			out.Plugins = append(out.Plugins, v)
		}
		return probe, nil
	}
	v, e := s.Plugins.runtimePlugin(ctx, w, actor, employee, account, pin.VersionID, catalogOnly)
	if e != nil {
		if !runtimeUnavailable(e) {
			return false, e
		}
		out.Problems = append(out.Problems, "plugin_authorization_changed:"+pin.PluginID)
		return false, nil
	}
	tools := v.Tools
	probed := false
	switch {
	case preferSaved && v.catalogValidated && probe:
		tools = append([]MCPTool{}, tools...)
		e = s.Plugins.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
			tools, e = t.SessionTools(ctx, session, snapshot.ID, v.VersionID, tools)
			return e
		})
	default:
		if probe {
			probed = true
		}
		tools, e = s.Plugins.sessionTools(probeCtx, w, actor, employee, session, snapshot.ID, account, v, probe)
	}
	v.Tools = authorizedPluginTools(tools, pin.ToolGrants)
	if snapshot != nil && snapshot.ProjectScope != nil {
		v.Tools = ApplyProjectToolPolicy(v, v.Tools, snapshot.ProjectScope.Permissions.ToolPolicy)
		if liveProjectPerms != nil {
			v.Tools = ApplyProjectToolPolicy(v, v.Tools, liveProjectPerms.ToolPolicy)
		}
	}
	if e != nil {
		out.Problems = append(out.Problems, "plugin_probe_failed:"+pin.PluginID)
		return probed, nil
	}
	if len(v.Tools) > 0 {
		out.Plugins = append(out.Plugins, v)
	}
	return probed, nil
}

func (s *RuntimeService) liveProjectPluginPins(ctx context.Context, w, employee string, scope *ProjectCapabilityPin) (map[string]PackagePlugin, *ProjectPermissions, []string, bool, error) {
	pins := map[string]PackagePlugin{}
	if s.Projects == nil {
		return pins, nil, []string{"project_access_revoked"}, true, nil
	}
	live, err := s.Projects.RuntimeProject(ctx, w, scope.ProjectID, employee)
	if err != nil {
		if runtimeUnavailable(err) {
			return pins, nil, []string{"project_access_revoked"}, true, nil
		}
		return pins, nil, nil, true, err
	}
	if live.Status != "active" || !live.AgentAssigned {
		return pins, nil, []string{"project_access_revoked"}, true, nil
	}
	liveByPlugin := make(map[string]ProjectPluginPin, len(live.Plugins))
	for _, lp := range live.Plugins {
		liveByPlugin[lp.PluginID] = lp
	}
	for _, oldPin := range scope.Plugins {
		livePin, ok := liveByPlugin[oldPin.PluginID]
		if !ok || livePin.VersionID != oldPin.VersionID {
			continue
		}
		if oldPin.AuthorizationID != "" {
			if livePin.AuthorizationID != oldPin.AuthorizationID {
				continue
			}
			if live.Permissions.ToolPolicy.RequireExplicitAuthorization && !livePin.ExplicitAuthorization {
				continue
			}
			if scope.Permissions.EnforceAuthorizationWhitelist && !slices.Contains(scope.Permissions.AllowedAuthorizationIDs, oldPin.AuthorizationID) {
				continue
			}
			if live.Permissions.EnforceAuthorizationWhitelist && !slices.Contains(live.Permissions.AllowedAuthorizationIDs, oldPin.AuthorizationID) {
				continue
			}
		}
		grants := intersectPluginGrants(oldPin.ToolGrants, livePin.ToolGrants)
		pins[oldPin.PluginID+":"+oldPin.VersionID] = PackagePlugin{
			PluginID:   oldPin.PluginID,
			VersionID:  oldPin.VersionID,
			ToolGrants: grants,
		}
	}
	perms := live.Permissions
	return pins, &perms, nil, false, nil
}

func intersectRuntime(discovered, current RuntimeResources) RuntimeResources {
	out := RuntimeResources{Skills: current.Skills, Plugins: []RuntimePlugin{}, Problems: append(discovered.Problems, current.Problems...)}
	out.CLIAccounts = current.CLIAccounts
	for _, p := range discovered.Plugins {
		for _, now := range current.Plugins {
			if p.PluginID != now.PluginID || p.VersionID != now.VersionID || p.AccountID != now.AccountID || p.AccountVersion != now.AccountVersion {
				continue
			}
			tools := []MCPTool{}
			for _, tool := range p.Tools {
				for _, live := range now.Tools {
					if tool.Name == live.Name && tool.SchemaDigest == live.SchemaDigest {
						tools = append(tools, tool)
						break
					}
				}
			}
			now.Tools = tools
			if len(tools) > 0 {
				out.Plugins = append(out.Plugins, now)
			}
		}
	}
	return out
}

func runtimeUnavailable(err error) bool {
	var e *Error
	return errors.Is(err, ErrWorkspaceMissing) || errors.As(err, &e) && (e.Status == 403 || e.Status == 404 || e.Status == 409 || e.Status == 422)
}

func (s *PluginService) sessionTools(ctx context.Context, w, actor, employee, session, snapshot string, pin RuntimeAccountPin, p RuntimePlugin, probe bool) ([]MCPTool, error) {
	var live []MCPTool
	if probe {
		var err error
		live, err = s.discoverRuntime(ctx, w, actor, employee, pin, p)
		if err != nil {
			return nil, err
		}
		if live == nil {
			live = []MCPTool{}
		}
	}
	var frozen []MCPTool
	err := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		var err error
		if probe {
			if err = t.NoteDiscoveredTools(ctx, pin, live); err != nil {
				return err
			}
		}
		frozen, err = t.SessionTools(ctx, session, snapshot, p.VersionID, live)
		return err
	})
	if err != nil || !probe {
		return frozen, err
	}
	return intersectTools(frozen, live), nil
}

func intersectTools(frozen, live []MCPTool) []MCPTool {
	out := []MCPTool{}
	for _, tool := range frozen {
		if slices.ContainsFunc(live, func(now MCPTool) bool { return tool.Name == now.Name && tool.SchemaDigest == now.SchemaDigest }) {
			out = append(out, tool)
		}
	}
	return out
}

func (s *PluginService) discoverRuntime(ctx context.Context, w, actor, employee string, pin RuntimeAccountPin, p RuntimePlugin) ([]MCPTool, error) {
	if s.Probe == nil {
		return nil, Fail("mcp_unavailable", 503, "MCP 未配置")
	}
	var definition Plugin
	var secret string
	err := s.Store.WithWorkspace(ctx, w, func(t PluginTx) error {
		if err := authorizeRuntime(ctx, t, actor, employee, func() error { return pluginAuthorize(ctx, t, actor, false) }); err != nil {
			return err
		}
		var e error
		definition, e = t.GetVersion(ctx, p.PluginID, p.VersionID)
		if e != nil {
			return e
		}
		a, e := pinnedConnection(ctx, t, employee, pin)
		if e != nil {
			return e
		}
		definition, e = definition.forAuthMethod(a.AuthMethod)
		if e != nil {
			return e
		}
		if a.ID != pin.ID || a.Version != pin.Version || !a.Enabled || (!a.Validated && definition.AuthType != "none") {
			return Fail("plugin_authorization_changed", 403, "插件账号已变更")
		}
		if definition.AuthType == "bearer" || definition.AuthType == "oauth" {
			secret = strings.TrimPrefix(p.Headers["Authorization"], "Bearer ")
		} else {
			secret = p.Headers[definition.HeaderName]
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	live, err := s.Probe.Probe(ctx, definition, secret)
	if err != nil {
		return nil, err
	}
	// Recheck after network I/O; a concurrent account change cannot issue a
	// configuration containing stale credentials to the original target.
	_, err = s.RuntimePlugin(ctx, w, actor, employee, pin, p.VersionID)
	return live, err
}

func (s *SkillService) RuntimeSkill(ctx context.Context, w, actor string, pin PackageSkill) (RuntimeSkill, error) {
	var out RuntimeSkill
	err := s.Store.WithWorkspace(ctx, w, func(t SkillTx) error {
		if err := authorizeRuntime(ctx, t, actor, "", func() error { return skillAuthorize(ctx, t, actor, false) }); err != nil {
			return err
		}
		current, err := t.Get(ctx, pin.SkillID)
		if err != nil {
			return err
		}
		if !current.Enabled {
			return Fail("skill_unavailable", 403, "技能已停用")
		}
		v, err := t.GetVersion(ctx, pin.SkillID, pin.VersionID)
		if err != nil {
			return err
		}
		if s.Assets == nil {
			return Fail("skill_storage_unavailable", 503, "技能资产存储不可用")
		}
		base := "workspaces/" + w + "/skills/"
		if current.Scope == "official" {
			base = "official/skills/"
		}
		if !strings.HasPrefix(v.StorageIdentity, "local:") || v.StorageIdentity != s.Assets.Identity() || v.KeyPrefix != base+pin.SkillID+"/versions/"+pin.VersionID {
			return Fail("skill_unavailable", 409, "此技能版本在当前挂载目录不可用")
		}
		out = RuntimeSkill{SkillID: pin.SkillID, VersionID: pin.VersionID, Name: v.TechnicalName, Description: v.Description, Scope: current.Scope}
		return nil
	})
	return out, err
}

func (s *PluginService) RuntimePlugin(ctx context.Context, w, actor, employee string, pin RuntimeAccountPin, version string) (RuntimePlugin, error) {
	return s.runtimePlugin(ctx, w, actor, employee, pin, version, false)
}

func (s *PluginService) runtimePlugin(ctx context.Context, w, actor, employee string, pin RuntimeAccountPin, version string, catalogOnly bool) (RuntimePlugin, error) {
	var out RuntimePlugin
	var expiryError error
	err := s.Store.WithConnection(ctx, w, pin.ID, func(t PluginTx) error {
		if err := authorizeRuntime(ctx, t, actor, employee, func() error { return pluginAuthorize(ctx, t, actor, false) }); err != nil {
			return err
		}
		current, err := t.Get(ctx, pin.PluginID)
		if err != nil {
			return err
		}
		if !current.Enabled {
			return Fail("plugin_unavailable", 403, "插件已停用")
		}
		p, err := t.GetVersion(ctx, pin.PluginID, version)
		if err != nil {
			return err
		}
		a, err := pinnedConnection(ctx, t, employee, pin)
		if err != nil {
			return err
		}
		if a.AuthorizationID != "" && catalogOnly {
			compatible, e := matchesAccountTarget(ctx, t, a, p)
			if e != nil {
				return e
			}
			if !compatible {
				return Fail("plugin_authorization_changed", 403, "插件认证目标已变更，请重新连接")
			}
		}
		p, err = p.forAuthMethod(a.AuthMethod)
		if err != nil {
			return err
		}
		if !a.Enabled || (!a.Validated && p.AuthType != "none") || a.ID != pin.ID || a.Version != pin.Version || a.PluginVersionID != version || pin.PluginVersionID != version {
			return Fail("plugin_authorization_changed", 403, "插件账号已变更或撤销，原会话不会切换账号")
		}
		source := a.Source
		if pin.Source == "project" {
			source = "project"
		}
		out = RuntimePlugin{SourceRevision: pin.SourceRevision, Source: source, PluginID: pin.PluginID, VersionID: version, AccountID: a.ID, AccountVersion: a.Version, Endpoint: p.Endpoint, Headers: map[string]string{}, Tools: a.Tools, catalogValidated: a.Validated}
		if p.CLI != nil || IsCLIPlugin(p.ID) {
			if a.Source != "agent" || employee == "" || !p.compatibleCLI() {
				return cliIncompatible()
			}
			out.cli = p.CLI
		}
		if catalogOnly {
			return nil // The trusted relay acquires real credentials at invocation.
		}
		secret, err := s.accessToken(ctx, t, w, p, a)
		var issue *Error
		if errors.As(err, &issue) && issue.Code == "oauth_reconnect" {
			expiryError = err
			a.Validated = false
			a.Version++
			return t.RefreshAccount(ctx, a)
		}
		if err != nil {
			return err
		}
		if out.cli != nil {
			out.cliSecret = secret
			return nil
		}
		switch p.AuthType {
		case "bearer", "oauth":
			out.Headers["Authorization"] = "Bearer " + secret
		case "api_key":
			out.Headers[p.HeaderName] = secret
		case "none":
		default:
			return Fail("plugin_unavailable", 422, "当前认证方式尚不支持执行")
		}
		return nil
	})
	if err == nil && expiryError != nil {
		return RuntimePlugin{}, expiryError
	}
	return out, err
}
