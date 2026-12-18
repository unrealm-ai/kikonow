package client

import (
	"errors"
	"fmt"
)

func employeeGroup() groupSpec {
	return groupSpec{
		name:   "employee",
		scopes: []string{"employee_self", "employee_full"},
		actions: []commandSpec{
			{group: "employee", action: "get", scopes: []string{"employee_self", "employee_full"}, setupFlags: flagsEmployeeGet},
			{group: "employee", action: "resources", scopes: []string{"employee_self", "employee_full"}, setupFlags: flagsEmployeeResources},
			{group: "employee", action: "update", scopes: []string{"employee_self", "employee_full"}, setupFlags: flagsEmployeeUpdate},
			{group: "employee", action: "list", scopes: []string{"employee_full"}, setupFlags: flagsEmployeeList},
			{group: "employee", action: "create", scopes: []string{"employee_full"}, setupFlags: flagsEmployeeCreate},
		},
	}
}

func flagsEmployeeGet() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("employee get")
	var key, employeeID string
	var page int
	b.fs.StringVar(&key, "config-key", "", "")
	b.fs.StringVar(&employeeID, "employee-id", "", "")
	b.fs.IntVar(&page, "page", 0, "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("config-key") {
			out["config_key"] = key
		}
		if b.set("employee-id") {
			out["employee_id"] = employeeID
		}
		if b.set("page") {
			out["page"] = page
		}
		return nil
	}
}

func flagsEmployeeResources() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("employee resources")
	var resourceType, id, name, purpose, employeeID string
	var page, pageSize int
	b.fs.StringVar(&resourceType, "resource-type", "", "")
	b.fs.StringVar(&id, "id", "", "")
	b.fs.StringVar(&name, "name", "", "")
	b.fs.StringVar(&purpose, "purpose", "", "")
	b.fs.StringVar(&employeeID, "employee-id", "", "")
	b.fs.IntVar(&page, "page", 0, "")
	b.fs.IntVar(&pageSize, "page-size", 0, "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("resource-type") {
			out["resource_type"] = resourceType
		}
		if b.set("id") {
			out["id"] = id
		}
		if b.set("name") {
			out["name"] = name
		}
		if b.set("purpose") {
			out["purpose"] = purpose
		}
		if b.set("employee-id") {
			out["employee_id"] = employeeID
		}
		if b.set("page") {
			out["page"] = page
		}
		if b.set("page-size") {
			out["page_size"] = pageSize
		}
		return requireString(out, "resource_type")
	}
}

func flagsEmployeeUpdate() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("employee update")
	var key, name, role, instruction, bindingJSON, employeeID string
	var version int64
	b.fs.StringVar(&key, "config-key", "", "")
	b.fs.Int64Var(&version, "version", 0, "")
	b.fs.StringVar(&name, "name", "", "")
	b.fs.StringVar(&role, "role", "", "")
	b.fs.StringVar(&instruction, "instruction", "", "")
	b.fs.StringVar(&bindingJSON, "binding", "", "")
	b.fs.StringVar(&employeeID, "employee-id", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("config-key") {
			out["config_key"] = key
		}
		if b.set("version") {
			out["version"] = version
		}
		if b.set("name") {
			out["name"] = name
		}
		if b.set("role") {
			out["role"] = role
		}
		if b.set("instruction") {
			out["instruction"] = instruction
		}
		if b.set("binding") {
			val, err := decodeAny(bindingJSON)
			if err != nil {
				return fmt.Errorf("--binding JSON 解析失败: %w", err)
			}
			out["binding"] = val
		}
		if b.set("employee-id") {
			out["employee_id"] = employeeID
		}
		if err := requireString(out, "config_key"); err != nil {
			return err
		}
		if _, ok := out["version"]; !ok {
			return errors.New("缺少必填参数 version")
		}
		return nil
	}
}

func flagsEmployeeList() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("employee list")
	var id, name string
	var page, pageSize int
	b.fs.StringVar(&id, "id", "", "")
	b.fs.StringVar(&name, "name", "", "")
	b.fs.IntVar(&page, "page", 0, "")
	b.fs.IntVar(&pageSize, "page-size", 0, "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("id") {
			out["id"] = id
		}
		if b.set("name") {
			out["name"] = name
		}
		if b.set("page") {
			out["page"] = page
		}
		if b.set("page-size") {
			out["page_size"] = pageSize
		}
		return nil
	}
}

func flagsEmployeeCreate() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("employee create")
	var name, role, instruction, modelID string
	b.fs.StringVar(&name, "name", "", "")
	b.fs.StringVar(&role, "role", "", "")
	b.fs.StringVar(&instruction, "instruction", "", "")
	b.fs.StringVar(&modelID, "model-id", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("name") {
			out["name"] = name
		}
		if b.set("role") {
			out["role"] = role
		}
		if b.set("instruction") {
			out["instruction"] = instruction
		}
		if b.set("model-id") {
			out["model_id"] = modelID
		}
		return requireString(out, "name")
	}
}
