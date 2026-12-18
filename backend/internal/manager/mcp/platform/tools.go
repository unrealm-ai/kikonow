package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"slices"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/defaultplugins"
	ps "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type Directory interface {
	Read(context.Context, ps.EmployeeManagementCaller, string) (ps.Agent, error)
	Employees(context.Context, ps.EmployeeManagementCaller, ps.ManagementQuery) (ps.ManagementPage[ps.EmployeeSummary], error)
	Resources(context.Context, ps.EmployeeManagementCaller, string, string, ps.ManagementQuery) (ps.ManagementPage[ps.ManagementResource], error)
	ResolveModel(context.Context, ps.EmployeeManagementCaller, string) (string, string, error)
}
type Agents interface {
	Create(context.Context, string, string, ps.AgentCreate) (ps.Agent, error)
	Update(context.Context, string, string, string, ps.AgentPatch) (ps.Agent, error)
}
type Packages interface {
	Get(context.Context, string, string, string, string) (ps.CapabilityPackage, error)
	List(context.Context, string, string, string, int, int) (ps.PackagePage, error)
	Update(context.Context, string, string, string, string, ps.PackagePatch) (ps.CapabilityPackage, error)
}
type Tools struct {
	Directory Directory
	Agents    Agents
	Packages  Packages
}

type toolResponse struct {
	Success bool   `json:"success"`
	Msg     string `json:"msg"`
	Code    string `json:"code,omitempty"`
	Data    any    `json:"data,omitempty"`
}

type targetInput struct {
	EmployeeID string `json:"employee_id,omitempty"`
}

func (v targetInput) target(c ps.EmployeeManagementCaller) (string, error) {
	if v.EmployeeID == "" {
		return c.Employee, nil
	}
	if !ps.ValidWorkspaceSubject(v.EmployeeID) {
		return "", invalid("员工 ID 无效")
	}
	return v.EmployeeID, nil
}
func invalid(s string) error { return ps.Fail("invalid_employee_management_request", 400, s) }

type getFields struct {
	Key  string `json:"config_key,omitempty"`
	Page int    `json:"page,omitempty"`
}
type resourceFields struct {
	ps.ManagementQuery
	Kind string `json:"resource_type"`
}
type createInput struct {
	Name        string `json:"name"`
	Role        string `json:"role,omitempty"`
	Instruction string `json:"instruction,omitempty"`
	ModelID     string `json:"model_id,omitempty"`
}
type bindingInput struct {
	PackageID  string `json:"package_id"`
	Kind       string `json:"resource_type"`
	Action     string `json:"action"`
	ResourceID string `json:"resource_id"`
	VersionID  string `json:"resource_version_id,omitempty"`
}
type updateFields struct {
	Key         string        `json:"config_key"`
	Version     int64         `json:"version"`
	Name        *string       `json:"name,omitempty"`
	Role        *string       `json:"role,omitempty"`
	Instruction *string       `json:"instruction,omitempty"`
	Binding     *bindingInput `json:"binding,omitempty"`
}

type getInput struct {
	targetInput
	getFields
}
type resourceInput struct {
	targetInput
	resourceFields
	Purpose string `json:"purpose,omitempty"`
}
type updateInput struct {
	targetInput
	updateFields
}

type configOption struct {
	Key         string `json:"key"`
	Description string `json:"description"`
	Writable    bool   `json:"writable"`
}

var configOptions = []configOption{
	{"profile", "名称和岗位职责", true},
	{"instruction", "岗位行为规范与约束", true},
	{"model", "当前基座模型及来源（只读）", false},
	{"capability_packages", "每个包的挂载与版本（一次查一页）", true},
}

func modelIdentity(a ps.Agent) (string, string) {
	if a.PlatformModelID != "" {
		return a.ManagementModelRef, "platform"
	}
	if a.ModelProfileID != "" {
		return a.ManagementModelRef, "workspace"
	}
	return "", ""
}
func (t Tools) get(ctx context.Context, c ps.EmployeeManagementCaller, i getInput) (any, error) {
	target, e := i.target(c)
	if e != nil {
		return nil, e
	}
	a, e := t.Directory.Read(ctx, c, target)
	if e != nil {
		return nil, e
	}
	if i.Key == "" {
		out := map[string]any{"overview": ps.ManagementSummary(a), "default_plugins": a.ManagementDefaults}
		if a.CanManage {
			out["available_configs"] = configOptions
		}
		return out, nil
	}
	if !a.CanManage {
		return nil, ps.Fail("employee_management_forbidden", 403, "你没有管理这位 AI 员工的权限，请联系管理员")
	}
	if i.Key == "capability_packages" {
		return t.packagePage(ctx, c, a, i.Page)
	}
	return configSection(a, i.Key)
}
func configSection(a ps.Agent, key string) (any, error) {
	d := map[string]any{"config_key": key, "version": a.Version}
	switch key {
	case "profile":
		d["name"], d["role"] = a.Name, a.Role
	case "instruction":
		d["instruction"] = a.Instruction
	case "model":
		d["model_id"], d["model_source"] = modelIdentity(a)
		d["name"], d["available"], d["writable"] = a.ModelName, a.ModelAvailable, false
	default:
		return nil, invalid("请使用 kiko employee get 返回的配置 key")
	}
	return d, nil
}

type packageSummary struct {
	ID       string             `json:"id"`
	Name     string             `json:"name"`
	Version  int64              `json:"version"`
	Editable bool               `json:"editable"`
	Skills   []ps.PackageSkill  `json:"skills"`
	MCPs     []ps.PackagePlugin `json:"mcps"`
}

func summarizePackage(p ps.CapabilityPackage) packageSummary {
	return packageSummary{p.ID, p.Name, p.Version, p.AssistantToolSet == "", p.Skills, p.Plugins}
}
func (t Tools) packagePage(ctx context.Context, c ps.EmployeeManagementCaller, a ps.Agent, page int) (any, error) {
	if page == 0 {
		page = 1
	}
	p, e := t.Packages.List(ctx, c.Workspace, c.Actor, a.ID, page, 20)
	if e != nil {
		return nil, e
	}
	out := ps.ManagementPage[packageSummary]{Items: []packageSummary{}, Total: p.Total, Page: p.Page, PageSize: p.PageSize}
	for _, v := range p.Items {
		out.Items = append(out.Items, summarizePackage(v))
	}
	return struct {
		ps.ManagementPage[packageSummary]
		Defaults []defaultplugins.Summary `json:"default_plugins"`
	}{out, a.ManagementDefaults}, nil
}
func (t Tools) resources(ctx context.Context, c ps.EmployeeManagementCaller, i resourceInput) (any, error) {
	if i.Purpose == "create" {
		if i.Kind != "model" || i.EmployeeID != "" {
			return nil, invalid("创建员工时只查询模型，不传员工 ID")
		}
		return t.Directory.Resources(ctx, c, "", i.Kind, i.ManagementQuery)
	}
	if i.Purpose != "" && i.Purpose != "update" {
		return nil, invalid("purpose 应为 create 或 update")
	}
	target, e := i.target(c)
	if e != nil {
		return nil, e
	}
	return t.Directory.Resources(ctx, c, target, i.Kind, i.ManagementQuery)
}

// Keep the preset range in sync with the numbered v3 portraits served under web/public/employee-avatars/v3.
const portraitPresetCount = 72

func (t Tools) create(ctx context.Context, c ps.EmployeeManagementCaller, i createInput) (any, error) {
	if c.Channel {
		return nil, ps.Fail("employee_creation_web_only", 403, "请使用有创建权限的 Web 账号创建员工")
	}
	id, source, e := t.Directory.ResolveModel(ctx, c, i.ModelID)
	if e != nil {
		return nil, e
	}
	r := ps.AgentCreate{Name: i.Name, Role: i.Role, Avatar: fmt.Sprintf("v3-%03d", rand.IntN(portraitPresetCount)+1), Instruction: i.Instruction}
	switch source {
	case "workspace":
		r.ModelProfileID = id
	case "platform":
		r.PlatformModelID = id
	default:
		return nil, invalid("请提供模型 ID 和模型来源")
	}
	a, e := t.Agents.Create(ctx, c.Workspace, c.Actor, r)
	if e != nil {
		return nil, e
	}
	return ps.ManagementSummary(a), nil
}

func (t Tools) update(ctx context.Context, c ps.EmployeeManagementCaller, i updateInput) (any, error) {
	target, e := i.target(c)
	if e != nil {
		return nil, e
	}
	current, e := t.Directory.Read(ctx, c, target)
	if e != nil {
		return nil, e
	}
	if !current.CanManage {
		return nil, ps.Fail("employee_management_forbidden", 403, "你没有管理这位 AI 员工的权限，请联系管理员")
	}
	if i.Version < 1 {
		return nil, invalid("请先读取要修改的配置，并传入其当前版本")
	}
	if e = i.validateSection(); e != nil {
		return nil, e
	}
	patch := ps.AgentPatch{Version: i.Version, Name: i.Name, Role: i.Role, Instruction: i.Instruction}
	if i.Key == "capability_packages" {
		return t.updateBinding(ctx, c, current, i.Version, *i.Binding)
	}
	a, e := t.Agents.Update(ctx, c.Workspace, c.Actor, target, patch)
	if e != nil {
		return nil, e
	}
	return configSection(a, i.Key)
}

func (i updateInput) validateSection() error {
	if i.Key == "model" {
		return invalid("此工具不支持修改模型，请在网页员工设置中保存")
	}
	if i.Key == "avatar" {
		return invalid("此工具不支持修改员工头像")
	}
	n := 0
	if i.Name != nil || i.Role != nil {
		n++
	}
	if i.Instruction != nil {
		n++
	}
	if i.Binding != nil {
		n++
	}
	if n == 1 {
		switch i.Key {
		case "profile":
			if i.Name != nil || i.Role != nil {
				return nil
			}
		case "instruction":
			if i.Instruction != nil {
				return nil
			}
		case "capability_packages":
			if i.Binding != nil {
				return nil
			}
		}
	}
	return invalid("一次只提交与 config_key 对应的一项配置")
}

func (t Tools) updateBinding(ctx context.Context, c ps.EmployeeManagementCaller, a ps.Agent, version int64, b bindingInput) (any, error) {
	if !ps.ValidWorkspaceSubject(b.PackageID) || !ps.ValidWorkspaceSubject(b.ResourceID) || b.Action != "add" && b.Action != "remove" ||
		b.Action == "add" && !ps.ValidWorkspaceSubject(b.VersionID) || b.Action == "remove" && b.VersionID != "" ||
		b.Kind != "skill" && b.Kind != "mcp" {
		return nil, invalid("请提供有效的包 ID、动作、资源类型、资源 ID 和对应版本")
	}
	p, e := t.Packages.Get(ctx, c.Workspace, c.Actor, a.ID, b.PackageID)
	if e != nil {
		return nil, e
	}
	if b.Kind == "mcp" {
		for _, plugin := range a.ManagementDefaults {
			if b.ResourceID == ps.CatalogID("plugin", plugin.Key) {
				if b.Action == "remove" {
					return nil, ps.Fail("platform_default_read_only", 409, plugin.Name+"由平台默认继承，无法为单个员工卸载")
				}
				message := plugin.Name + "已由平台默认继承，无需挂载。"
				if plugin.Status == "available" {
					message += "可以直接让员工在任务中使用。"
				}
				return map[string]any{"outcome": "already_inherited", "message": message, "default_plugin": plugin}, nil
			}
		}
	}
	if p.AssistantToolSet != "" {
		return nil, ps.Fail("builtin_package_read_only", 409, "不能修改内置包的挂载")
	}
	if p.Version != version {
		return nil, ps.Fail("package_version_conflict", 409, "能力包已更新，请重新查询")
	}
	patch := ps.PackagePatch{Version: version}
	if b.Kind == "skill" {
		patch.Skills, e = changeBindings(p.Skills, func(v ps.PackageSkill) string { return v.SkillID }, ps.PackageSkill{SkillID: b.ResourceID, VersionID: b.VersionID}, b)
	} else {
		patch.Plugins, e = changeBindings(p.Plugins, func(v ps.PackagePlugin) string { return v.PluginID }, ps.PackagePlugin{PluginID: b.ResourceID, VersionID: b.VersionID}, b)
	}
	if e != nil {
		return nil, e
	}
	if patch.Skills == nil && patch.Plugins == nil {
		return summarizePackage(p), nil
	}
	p, e = t.Packages.Update(ctx, c.Workspace, c.Actor, a.ID, b.PackageID, patch)
	if e != nil {
		return nil, e
	}
	return summarizePackage(p), nil
}
func changeBindings[T comparable](items []T, id func(T) string, add T, b bindingInput) (*[]T, error) {
	idx := slices.IndexFunc(items, func(v T) bool { return id(v) == b.ResourceID })
	if b.Action == "add" {
		if idx < 0 {
			items = append(items, add)
			return &items, nil
		}
		if items[idx] == add {
			return nil, nil
		}
		return nil, ps.Fail("resource_already_attached", 409, "资源已挂载；本工具不更换已挂载资源的版本")
	}
	if idx < 0 {
		return nil, nil
	}
	items = slices.Delete(items, idx, idx+1)
	return &items, nil
}

// Call executes an employee management CLI action with ordinary-vs-assistant
// profile enforcement and injects the verified management caller into ctx.
func (t Tools) Call(ctx context.Context, caller ps.EmployeeManagementCaller, assistant bool, action string, rawArgs []byte) (any, int) {
	ctx = ps.WithEmployeeManagement(ctx, caller)
	decode := func(dst any) error {
		if len(bytes.TrimSpace(rawArgs)) == 0 {
			return nil
		}
		dec := json.NewDecoder(bytes.NewReader(rawArgs))
		dec.DisallowUnknownFields()
		return dec.Decode(dst)
	}
	var (
		data any
		err  error
	)
	switch action {
	case "get":
		if assistant {
			var in getInput
			if err = decode(&in); err == nil {
				data, err = t.get(ctx, caller, in)
			}
		} else {
			var in getFields
			if err = decode(&in); err == nil {
				data, err = t.get(ctx, caller, getInput{getFields: in})
			}
		}
	case "resources":
		if assistant {
			var in resourceInput
			if err = decode(&in); err == nil {
				data, err = t.resources(ctx, caller, in)
			}
		} else {
			var in resourceFields
			if err = decode(&in); err == nil {
				data, err = t.resources(ctx, caller, resourceInput{resourceFields: in})
			}
		}
	case "update":
		if assistant {
			var in updateInput
			if err = decode(&in); err == nil {
				data, err = t.update(ctx, caller, in)
			}
		} else {
			var in updateFields
			if err = decode(&in); err == nil {
				data, err = t.update(ctx, caller, updateInput{updateFields: in})
			}
		}
	case "list":
		if !assistant {
			return toolResponse{Msg: "当前员工无权列出工作区员工", Code: "employee_management_forbidden"}, http.StatusForbidden
		}
		var in ps.ManagementQuery
		if err = decode(&in); err == nil {
			data, err = t.Directory.Employees(ctx, caller, in)
		}
	case "create":
		if !assistant {
			return toolResponse{Msg: "当前员工无权创建新员工", Code: "employee_management_forbidden"}, http.StatusForbidden
		}
		var in createInput
		if err = decode(&in); err == nil {
			data, err = t.create(ctx, caller, in)
		}
	default:
		return toolResponse{Msg: "不支持的员工管理命令", Code: "invalid_employee_management_request"}, http.StatusBadRequest
	}
	if err == nil {
		return toolResponse{Success: true, Msg: "操作成功", Data: data}, http.StatusOK
	}
	var business *ps.Error
	if errors.As(err, &business) {
		return toolResponse{Msg: business.Message, Code: business.Code}, business.Status
	}
	if errors.Is(err, ps.ErrWorkspaceMissing) {
		return toolResponse{Msg: "找不到请求的资源", Code: "not_found"}, http.StatusNotFound
	}
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &syntaxErr) || errors.As(err, &typeErr) || err.Error() != "" && bytes.Contains([]byte(err.Error()), []byte("unknown field")) {
		return toolResponse{Msg: "请求参数无效", Code: "invalid_employee_management_request"}, http.StatusBadRequest
	}
	return toolResponse{Msg: "员工管理操作未完成，请稍后重试", Code: "employee_management_unavailable"}, http.StatusServiceUnavailable
}
