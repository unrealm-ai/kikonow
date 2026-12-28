package service

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

type ProjectService struct {
	Store   ProjectStore
	Runtime ProjectRuntimeStore
}

func projectAuthorize(ctx context.Context, t ProjectTx, actor string, write bool) (Member, error) {
	m, err := t.Member(ctx, actor)
	if errors.Is(err, ErrWorkspaceMissing) || err == nil && m.Status != "active" {
		return m, Fail("workspace_forbidden", 403, "没有工作区访问权限")
	}
	if err != nil {
		return m, err
	}
	if write && m.Role != "owner" && m.Role != "admin" {
		return m, Fail("forbidden", 403, "只有工作区管理员可管理项目")
	}
	return m, nil
}

func isWorkspaceAdmin(m Member) bool {
	return m.Role == "owner" || m.Role == "admin"
}

func (s *ProjectService) List(ctx context.Context, workspace, actor string, filter ProjectListFilter, page, pageSize int) (ProjectPage, error) {
	out := ProjectPage{Items: []ProjectSummary{}, Page: page, PageSize: pageSize}
	if err := pageValid(page, pageSize); err != nil {
		return out, err
	}
	filter.Query = strings.TrimSpace(filter.Query)
	if utf8.RuneCountInString(filter.Query) > 200 || strings.ContainsRune(filter.Query, '\x00') {
		return out, Fail("invalid_filter", 400, "项目搜索关键词无效")
	}
	if filter.Status == "" {
		filter.Status = "active"
	}
	if filter.Status != "active" && filter.Status != "archived" && filter.Status != "all" {
		return out, Fail("invalid_filter", 400, "项目状态筛选无效")
	}
	if filter.AgentID != "" && !agentUUID(filter.AgentID) {
		return out, Fail("invalid_filter", 400, "员工标识无效")
	}
	err := s.Store.WithWorkspace(ctx, workspace, func(t ProjectTx) error {
		m, e := projectAuthorize(ctx, t, actor, false)
		if e != nil {
			return e
		}
		out.Items, out.Total, e = t.List(ctx, actor, isWorkspaceAdmin(m), filter, page, pageSize)
		return e
	})
	return out, err
}

func (s *ProjectService) Get(ctx context.Context, workspace, actor, projectID string) (ProjectDetail, error) {
	var out ProjectDetail
	err := s.Store.WithWorkspace(ctx, workspace, func(t ProjectTx) error {
		m, e := projectAuthorize(ctx, t, actor, false)
		if e != nil {
			return e
		}
		out, e = t.Get(ctx, actor, isWorkspaceAdmin(m), projectID)
		if e == nil {
			computeProjectDetailEffective(&out)
		}
		return e
	})
	return out, err
}

func (s *ProjectService) Create(ctx context.Context, workspace, actor string, req ProjectCreate) (ProjectDetail, error) {
	var out ProjectDetail
	name, desc, err := validateProjectMeta(req.Name, req.Description)
	if err != nil {
		return out, err
	}
	perms := DefaultProjectPermissions()
	if req.Permissions != nil {
		perms = *req.Permissions
	}
	if err := validateProjectPermissions(&perms); err != nil {
		return out, err
	}
	agents, err := normalizeCreateProjectAgents(req.AgentIDs)
	if err != nil {
		return out, err
	}
	if err := validateProjectPluginInputs(req.Plugins); err != nil {
		return out, err
	}
	err = s.Store.WithWorkspace(ctx, workspace, func(t ProjectTx) error {
		m, e := projectAuthorize(ctx, t, actor, true)
		if e != nil {
			return e
		}
		if e = validatePermissionsReferences(ctx, t, perms, nil); e != nil {
			return e
		}
		if e = validateProjectAgentsInWorkspace(ctx, t, agents); e != nil {
			return e
		}
		resolvedPlugins, e := resolveProjectPluginsInWorkspace(ctx, t, req.Plugins)
		if e != nil {
			return e
		}
		project := ProjectSummary{
			ID:          NewID(),
			WorkspaceID: workspace,
			Name:        name,
			Description: desc,
			Status:      "active",
			Version:     1,
			Permissions: perms,
			CreatedBy:   actor,
		}
		if e = t.Create(ctx, project, agents, resolvedPlugins); e != nil {
			return e
		}
		out, e = t.Get(ctx, actor, isWorkspaceAdmin(m), project.ID)
		if e == nil {
			computeProjectDetailEffective(&out)
		}
		return e
	})
	return out, err
}

func (s *ProjectService) Update(ctx context.Context, workspace, actor, projectID string, req ProjectPatch) (ProjectDetail, error) {
	var out ProjectDetail
	if req.Version < 1 {
		return out, Fail("invalid_request", 400, "请提供当前项目版本号")
	}
	if req.Name == nil && req.Description == nil && req.Status == nil && req.Permissions == nil {
		return out, Fail("invalid_request", 400, "没有需要更新的项目字段")
	}
	err := s.Store.WithWorkspace(ctx, workspace, func(t ProjectTx) error {
		m, e := projectAuthorize(ctx, t, actor, true)
		if e != nil {
			return e
		}
		current, e := t.Get(ctx, actor, isWorkspaceAdmin(m), projectID)
		if e != nil {
			return e
		}
		if current.Version != req.Version {
			return Fail("project_version_conflict", 409, "项目已被其他人修改，请刷新后重试")
		}
		updated := current.ProjectSummary
		if req.Name != nil {
			updated.Name = *req.Name
		}
		if req.Description != nil {
			updated.Description = *req.Description
		}
		updated.Name, updated.Description, e = validateProjectMeta(updated.Name, updated.Description)
		if e != nil {
			return e
		}
		if req.Status != nil {
			if *req.Status != "active" && *req.Status != "archived" {
				return Fail("invalid_request", 400, "项目状态必须为 active 或 archived")
			}
			updated.Status = *req.Status
		}
		if req.Permissions != nil {
			nextPerms := *req.Permissions
			if e = validateProjectPermissions(&nextPerms); e != nil {
				return e
			}
			if e = validatePermissionsReferences(ctx, t, nextPerms, &current.Permissions); e != nil {
				return e
			}
			updated.Permissions = nextPerms
		}
		if e = t.Update(ctx, updated, req.Version); e != nil {
			return e
		}
		out, e = t.Get(ctx, actor, isWorkspaceAdmin(m), projectID)
		if e == nil {
			computeProjectDetailEffective(&out)
		}
		return e
	})
	return out, err
}

func (s *ProjectService) ReplaceAgents(ctx context.Context, workspace, actor, projectID string, req ProjectAgentsReplace) (ProjectDetail, error) {
	var out ProjectDetail
	if req.Version < 1 {
		return out, Fail("invalid_request", 400, "请提供当前项目版本号")
	}
	if len(req.Agents) > 100 {
		return out, Fail("project_agent_invalid", 422, "单个项目最多关联 100 名 AI 员工")
	}
	seen := make(map[string]bool, len(req.Agents))
	for _, item := range req.Agents {
		if !agentUUID(item.AgentID) || seen[item.AgentID] {
			return out, Fail("project_agent_invalid", 422, "项目 AI 员工标识无效或重复")
		}
		seen[item.AgentID] = true
	}
	err := s.Store.WithWorkspace(ctx, workspace, func(t ProjectTx) error {
		m, e := projectAuthorize(ctx, t, actor, true)
		if e != nil {
			return e
		}
		current, e := t.Get(ctx, actor, isWorkspaceAdmin(m), projectID)
		if e != nil {
			return e
		}
		if current.Version != req.Version {
			return Fail("project_version_conflict", 409, "项目已被其他人修改，请刷新后重试")
		}
		if e = validateProjectAgentsInWorkspace(ctx, t, req.Agents); e != nil {
			return e
		}
		if e = t.ReplaceAgents(ctx, projectID, req.Version, req.Agents); e != nil {
			return e
		}
		out, e = t.Get(ctx, actor, isWorkspaceAdmin(m), projectID)
		if e == nil {
			computeProjectDetailEffective(&out)
		}
		return e
	})
	return out, err
}

func (s *ProjectService) ReplacePlugins(ctx context.Context, workspace, actor, projectID string, req ProjectPluginsReplace) (ProjectDetail, error) {
	var out ProjectDetail
	if req.Version < 1 {
		return out, Fail("invalid_request", 400, "请提供当前项目版本号")
	}
	if err := validateProjectPluginInputs(req.Plugins); err != nil {
		return out, err
	}
	err := s.Store.WithWorkspace(ctx, workspace, func(t ProjectTx) error {
		m, e := projectAuthorize(ctx, t, actor, true)
		if e != nil {
			return e
		}
		current, e := t.Get(ctx, actor, isWorkspaceAdmin(m), projectID)
		if e != nil {
			return e
		}
		if current.Version != req.Version {
			return Fail("project_version_conflict", 409, "项目已被其他人修改，请刷新后重试")
		}
		resolved, e := resolveProjectPluginsInWorkspace(ctx, t, req.Plugins)
		if e != nil {
			return e
		}
		if e = t.ReplacePlugins(ctx, projectID, req.Version, resolved); e != nil {
			return e
		}
		out, e = t.Get(ctx, actor, isWorkspaceAdmin(m), projectID)
		if e == nil {
			computeProjectDetailEffective(&out)
		}
		return e
	})
	return out, err
}

func (s *ProjectService) RuntimeProject(ctx context.Context, workspace, projectID, employee string) (ProjectRuntimeSnapshot, error) {
	if s == nil || s.Runtime == nil {
		return ProjectRuntimeSnapshot{}, Fail("project_unavailable", 503, "项目运行时未配置")
	}
	return s.Runtime.RuntimeProject(ctx, workspace, projectID, employee)
}

func validateProjectMeta(name, desc string) (string, string, error) {
	name = strings.TrimSpace(name)
	desc = strings.TrimSpace(desc)
	if name == "" || utf8.RuneCountInString(name) > 120 || strings.ContainsRune(name, '\x00') {
		return "", "", Fail("invalid_request", 400, "项目名称须为 1 至 120 个字符")
	}
	if utf8.RuneCountInString(desc) > 2000 || strings.ContainsRune(desc, '\x00') {
		return "", "", Fail("invalid_request", 400, "项目简介不能超过 2000 个字符")
	}
	return name, desc, nil
}

func validateProjectPermissions(p *ProjectPermissions) error {
	switch p.MemberAccess.Mode {
	case "":
		p.MemberAccess.Mode = "workspace"
	case "workspace", "allowlist", "denylist":
	default:
		return Fail("project_permissions_invalid", 422, "项目成员访问模式无效")
	}
	var err error
	if p.MemberAccess.AllowUserIDs, err = cleanUUIDList(p.MemberAccess.AllowUserIDs, 200, "project_permissions_invalid"); err != nil {
		return err
	}
	if p.MemberAccess.DenyUserIDs, err = cleanUUIDList(p.MemberAccess.DenyUserIDs, 200, "project_permissions_invalid"); err != nil {
		return err
	}
	switch p.ToolPolicy.Mode {
	case "":
		p.ToolPolicy.Mode = "allow_all"
	case "allow_all", "read_only", "allowlist", "denylist":
	default:
		return Fail("project_permissions_invalid", 422, "项目工具权限模式无效")
	}
	if p.ToolPolicy.AllowedTools, err = cleanToolRuleList(p.ToolPolicy.AllowedTools, "allowed_tools"); err != nil {
		return err
	}
	if p.ToolPolicy.DeniedTools, err = cleanToolRuleList(p.ToolPolicy.DeniedTools, "denied_tools"); err != nil {
		return err
	}
	if p.AllowedAuthorizationIDs, err = cleanUUIDList(p.AllowedAuthorizationIDs, 100, "project_permissions_invalid"); err != nil {
		return err
	}
	return nil
}

func cleanUUIDList(items []string, max int, code string) ([]string, error) {
	if len(items) > max {
		return nil, Fail(code, 422, "标识列表超过上限")
	}
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		id := strings.TrimSpace(raw)
		if !agentUUID(id) {
			return nil, Fail(code, 422, "标识格式无效")
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out, nil
}

func validatePermissionsReferences(ctx context.Context, t ProjectTx, next ProjectPermissions, prev *ProjectPermissions) error {
	var newUsers []string
	var prevAllow, prevDeny []string
	if prev != nil {
		prevAllow = prev.MemberAccess.AllowUserIDs
		prevDeny = prev.MemberAccess.DenyUserIDs
	}
	for _, id := range next.MemberAccess.AllowUserIDs {
		if !slices.Contains(prevAllow, id) && !slices.Contains(newUsers, id) {
			newUsers = append(newUsers, id)
		}
	}
	for _, id := range next.MemberAccess.DenyUserIDs {
		if !slices.Contains(prevDeny, id) && !slices.Contains(newUsers, id) {
			newUsers = append(newUsers, id)
		}
	}
	if len(newUsers) > 0 {
		ok, err := t.ActiveMembersExist(ctx, newUsers)
		if err != nil {
			return err
		}
		if !ok {
			return Fail("project_permissions_invalid", 422, "成员访问名单包含非当前工作区有效成员")
		}
	}
	if len(next.AllowedAuthorizationIDs) > 0 {
		ok, err := t.SharedAuthorizationsExist(ctx, next.AllowedAuthorizationIDs)
		if err != nil {
			return err
		}
		if !ok {
			return Fail("project_permissions_invalid", 422, "授权白名单包含无效或非工作区共享授权")
		}
	}
	return nil
}

func normalizeCreateProjectAgents(ids []string) ([]ProjectAgentInput, error) {
	if len(ids) > 100 {
		return nil, Fail("project_agent_invalid", 422, "单个项目最多关联 100 名 AI 员工")
	}
	out := make([]ProjectAgentInput, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !agentUUID(id) || seen[id] {
			return nil, Fail("project_agent_invalid", 422, "项目 AI 员工标识无效或重复")
		}
		seen[id] = true
		out = append(out, ProjectAgentInput{AgentID: id, Enabled: true})
	}
	return out, nil
}

func validateProjectAgentsInWorkspace(ctx context.Context, t ProjectTx, agents []ProjectAgentInput) error {
	if len(agents) == 0 {
		return nil
	}
	assistantID, err := t.AssistantAgentID(ctx)
	if err != nil {
		return err
	}
	ids := make([]string, 0, len(agents))
	for _, item := range agents {
		if assistantID != "" && item.AgentID == assistantID {
			return Fail("project_super_agent_cannot_be_employee", 422, "AI 助手不能作为项目执行 AI 员工加入项目")
		}
		ids = append(ids, item.AgentID)
	}
	ok, err := t.AgentsExist(ctx, ids)
	if err != nil {
		return err
	}
	if !ok {
		return Fail("project_agent_invalid", 422, "项目包含不存在或不属于当前工作区的 AI 员工")
	}
	return nil
}

func validateProjectPluginInputs(plugins []ProjectPluginInput) error {
	if len(plugins) > 100 {
		return Fail("project_plugin_invalid", 422, "单个项目最多配置 100 个插件")
	}
	seen := make(map[string]bool, len(plugins))
	for _, item := range plugins {
		if !agentUUID(item.PluginID) || seen[item.PluginID] {
			return Fail("project_plugin_invalid", 422, "插件标识无效或重复")
		}
		if item.VersionID != "" && !agentUUID(item.VersionID) {
			return Fail("project_plugin_invalid", 422, "插件版本标识无效")
		}
		if item.AuthorizationID != "" && !agentUUID(item.AuthorizationID) {
			return Fail("project_authorization_invalid", 422, "插件授权标识无效")
		}
		if IsCLIPlugin(item.PluginID) {
			return Fail("project_plugin_invalid", 422, "项目暂不支持绑定 CLI 类型插件")
		}
		if item.ToolGrants != nil && !validPluginToolGrants(*item.ToolGrants) {
			return Fail("project_plugin_invalid", 422, "插件工具白名单配置无效")
		}
		seen[item.PluginID] = true
	}
	return nil
}

func resolveProjectPluginsInWorkspace(ctx context.Context, t ProjectTx, plugins []ProjectPluginInput) ([]ProjectPluginInput, error) {
	resolved := make([]ProjectPluginInput, 0, len(plugins))
	for _, item := range plugins {
		out, err := t.ResolvePluginInput(ctx, item)
		if err != nil {
			return nil, err
		}
		resolved = append(resolved, out)
	}
	return resolved, nil
}

func computeProjectDetailEffective(d *ProjectDetail) {
	summary := ProjectEffectiveSummary{
		TotalPluginCount: len(d.Plugins),
	}
	for i := range d.Agents {
		if d.Agents[i].Enabled && d.Agents[i].AgentEnabled {
			summary.EnabledAgentCount++
		}
	}
	for i := range d.Plugins {
		EvaluateProjectPlugin(&d.Plugins[i], d.Permissions)
		if d.Plugins[i].EffectiveStatus == "ready" {
			summary.ReadyPluginCount++
			summary.EffectiveToolCount += len(d.Plugins[i].EffectiveTools)
		}
	}
	d.EffectiveSummary = summary
}
