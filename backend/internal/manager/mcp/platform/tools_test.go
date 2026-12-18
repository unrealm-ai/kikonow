package platform

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	ps "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type fixture struct {
	agent  ps.Agent
	pkg    ps.CapabilityPackage
	caller ps.EmployeeManagementCaller
}

func (f *fixture) Read(ctx context.Context, c ps.EmployeeManagementCaller, id string) (ps.Agent, error) {
	if got, ok := ps.EmployeeManagementFrom(ctx); !ok || got != f.caller {
		return ps.Agent{}, invalid("missing context caller")
	}
	if c != f.caller || id != f.agent.ID {
		return ps.Agent{}, invalid("wrong identity")
	}
	return f.agent, nil
}
func (*fixture) Employees(context.Context, ps.EmployeeManagementCaller, ps.ManagementQuery) (ps.ManagementPage[ps.EmployeeSummary], error) {
	return ps.ManagementPage[ps.EmployeeSummary]{}, nil
}
func (*fixture) Resources(_ context.Context, _ ps.EmployeeManagementCaller, _ string, kind string, q ps.ManagementQuery) (ps.ManagementPage[ps.ManagementResource], error) {
	return ps.ManagementPage[ps.ManagementResource]{Page: q.Page, Items: []ps.ManagementResource{{ID: q.ID, Name: q.Name, Source: kind}}}, nil
}
func (*fixture) ResolveModel(context.Context, ps.EmployeeManagementCaller, string) (string, string, error) {
	return "00000000-0000-0000-0000-000000000010", "workspace", nil
}
func (*fixture) Create(context.Context, string, string, ps.AgentCreate) (ps.Agent, error) {
	return ps.Agent{}, nil
}
func (f *fixture) Update(ctx context.Context, _, actor, id string, p ps.AgentPatch) (ps.Agent, error) {
	if got, ok := ps.EmployeeManagementFrom(ctx); !ok || got != f.caller {
		return ps.Agent{}, invalid("missing context caller")
	}
	if actor != f.caller.Actor || id != f.agent.ID || p.Version != f.agent.Version {
		return ps.Agent{}, invalid("wrong identity/version")
	}
	f.agent.Version++
	if p.Instruction != nil {
		f.agent.Instruction = *p.Instruction
	}
	if p.ModelProfileID != nil {
		f.agent.ModelProfileID = *p.ModelProfileID
	}
	return f.agent, nil
}
func (f *fixture) Get(context.Context, string, string, string, string) (ps.CapabilityPackage, error) {
	return f.pkg, nil
}
func (f *fixture) List(context.Context, string, string, string, int, int) (ps.PackagePage, error) {
	return ps.PackagePage{Items: []ps.CapabilityPackage{f.pkg}}, nil
}
func (f *fixture) UpdatePackage(p ps.PackagePatch) (ps.CapabilityPackage, error) {
	f.pkg.Version++
	f.pkg.Skills = *p.Skills
	return f.pkg, nil
}

type fixturePackages struct{ *fixture }

func (f fixturePackages) Update(ctx context.Context, _, _, _, _ string, p ps.PackagePatch) (ps.CapabilityPackage, error) {
	if got, ok := ps.EmployeeManagementFrom(ctx); !ok || got != f.caller {
		return ps.CapabilityPackage{}, invalid("missing context caller")
	}
	return f.UpdatePackage(p)
}

func TestEmployeeManagementCLIContract(t *testing.T) {
	ctx := t.Context()
	const employee = "00000000-0000-0000-0000-000000000001"
	const pkg = "00000000-0000-0000-0000-000000000002"
	const skill = "00000000-0000-0000-0000-000000000003"
	const version = "00000000-0000-0000-0000-000000000004"
	f := &fixture{
		agent:  ps.Agent{ID: employee, Name: "测试", Instruction: "保密岗位设定", Version: 3},
		pkg:    ps.CapabilityPackage{ID: pkg, Version: 1},
		caller: ps.EmployeeManagementCaller{Employee: employee, Actor: "实际操作者"},
	}
	handler := Tools{Directory: f, Agents: f, Packages: fixturePackages{f}}

	call := func(assistant bool, action string, args map[string]any) (map[string]any, int) {
		t.Helper()
		var raw []byte
		if args != nil {
			var err error
			raw, err = json.Marshal(args)
			if err != nil {
				t.Fatal(err)
			}
		}
		resp, status := handler.Call(ctx, f.caller, assistant, action, raw)
		b, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out, status
	}
	check := func(assistant bool, action string, args map[string]any, wantOK bool) map[string]any {
		t.Helper()
		r, _ := call(assistant, action, args)
		if r["success"] != wantOK {
			t.Fatalf("%s assistant=%v got %#v", action, assistant, r)
		}
		return r
	}

	// Ordinary employee cannot pass assistant-only fields or call list/create.
	if _, status := call(false, "get", map[string]any{"employee_id": employee}); status != http.StatusBadRequest {
		t.Fatalf("ordinary employee get with employee_id must fail 400, got %d", status)
	}
	if _, status := call(false, "resources", map[string]any{"resource_type": "model", "purpose": "create"}); status != http.StatusBadRequest {
		t.Fatalf("ordinary employee resources with purpose must fail 400, got %d", status)
	}
	if _, status := call(false, "list", nil); status != http.StatusForbidden {
		t.Fatalf("ordinary employee list must fail 403, got %d", status)
	}
	if _, status := call(false, "create", map[string]any{"name": "新员工"}); status != http.StatusForbidden {
		t.Fatalf("ordinary employee create must fail 403, got %d", status)
	}

	// Assistant accepts purpose=update and list/create.
	check(true, "resources", map[string]any{"resource_type": "skill", "purpose": "update"}, true)
	check(true, "list", nil, true)

	// Ordinary employee read/update flow + context caller propagation.
	overview := check(false, "get", nil, true)["data"].(map[string]any)
	if len(overview) != 2 || overview["available_configs"] != nil {
		t.Fatal("unauthorized catalog", overview)
	}
	check(false, "get", map[string]any{"config_key": "instruction"}, false)
	f.agent.CanManage = true
	overview = check(false, "get", nil, true)["data"].(map[string]any)
	if len(overview) != 3 || overview["available_configs"] == nil {
		t.Fatal(overview)
	}
	check(false, "update", map[string]any{"config_key": "instruction", "instruction": "新设定", "name": nil, "role": nil, "binding": nil, "version": 3}, true)
	read := check(false, "get", map[string]any{"config_key": "instruction"}, true)["data"].(map[string]any)
	if read["instruction"] != "新设定" || read["version"] != float64(4) {
		t.Fatal(read)
	}
	check(false, "update", map[string]any{"config_key": "instruction", "instruction": "旧版本", "version": 3}, false)
	check(false, "update", map[string]any{"config_key": "profile", "name": "不应用", "instruction": "混合", "version": 4}, false)
	check(false, "resources", map[string]any{"resource_type": "skill", "id": skill, "name": "物流", "page": 2}, true)
	check(false, "update", map[string]any{"config_key": "capability_packages", "version": 1, "binding": map[string]any{"package_id": pkg, "resource_type": "skill", "action": "add", "resource_id": skill, "resource_version_id": version}}, true)
	read = check(false, "get", map[string]any{"config_key": "capability_packages"}, true)["data"].(map[string]any)
	p := read["items"].([]any)[0].(map[string]any)
	if p["version"] != float64(2) || p["skills"].([]any)[0].(map[string]any)["version_id"] != version {
		t.Fatal(p)
	}
	check(false, "update", map[string]any{"config_key": "capability_packages", "version": 2, "binding": map[string]any{"package_id": pkg, "resource_type": "skill", "action": "remove", "resource_id": skill}}, true)
	if len(f.pkg.Skills) != 0 {
		t.Fatal(f.pkg.Skills)
	}
	for _, disallowed := range []string{"avatar", "model"} {
		check(false, "update", map[string]any{"config_key": disallowed, "version": 1}, false)
	}
}
