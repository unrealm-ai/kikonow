package client

import (
	"errors"
	"fmt"
	"strings"
)

func todoGroup() groupSpec {
	return groupSpec{
		name:   "todo",
		scopes: []string{"todo"},
		actions: []commandSpec{
			{group: "todo", action: "list", scopes: []string{"todo"}, chatOnly: true, setupFlags: flagsTodoList},
			{group: "todo", action: "create", scopes: []string{"todo"}, chatOnly: true, setupFlags: flagsTodoCreate},
			{group: "todo", action: "start", scopes: []string{"todo"}, chatOnly: true, setupFlags: flagsTodoVersioned("todo start")},
			{group: "todo", action: "update", scopes: []string{"todo"}, chatOnly: true, setupFlags: flagsTodoUpdate},
			{group: "todo", action: "cancel", scopes: []string{"todo"}, chatOnly: true, setupFlags: flagsTodoVersioned("todo cancel")},
		},
	}
}

func flagsTodoList() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("todo list")
	var limit int
	var cursor string
	b.fs.IntVar(&limit, "limit", 0, "")
	b.fs.StringVar(&cursor, "cursor", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("limit") {
			out["limit"] = limit
		}
		if b.set("cursor") {
			out["cursor"] = cursor
		}
		return nil
	}
}

func flagsTodoCreate() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("todo create")
	var instruction, title, filesJSON string
	b.fs.StringVar(&instruction, "instruction", "", "")
	b.fs.StringVar(&title, "title", "", "")
	b.fs.StringVar(&filesJSON, "files", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("instruction") {
			out["instruction"] = instruction
		}
		if b.set("title") {
			out["title"] = title
		}
		if b.set("files") {
			val, err := decodeAny(filesJSON)
			if err != nil {
				return fmt.Errorf("--files JSON 解析失败: %w", err)
			}
			out["files"] = val
		}
		return requireString(out, "instruction")
	}
}

func flagsTodoUpdate() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("todo update")
	var taskID, expectedVersion, instruction, filesJSON string
	b.fs.StringVar(&taskID, "task-id", "", "")
	b.fs.StringVar(&expectedVersion, "expected-version", "", "")
	b.fs.StringVar(&instruction, "instruction", "", "")
	b.fs.StringVar(&filesJSON, "files", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("task-id") {
			out["task_id"] = taskID
		}
		if b.set("expected-version") {
			out["expected_version"] = expectedVersion
		}
		if b.set("instruction") {
			out["instruction"] = instruction
		}
		if b.set("files") {
			val, err := decodeAny(filesJSON)
			if err != nil {
				return fmt.Errorf("--files JSON 解析失败: %w", err)
			}
			out["files"] = val
		}
		if err := requireString(out, "task_id"); err != nil {
			return err
		}
		if err := requireString(out, "expected_version"); err != nil {
			return err
		}
		hasInstruction := false
		if s, ok := out["instruction"].(string); ok && strings.TrimSpace(s) != "" {
			hasInstruction = true
		}
		_, hasFiles := out["files"]
		if !hasInstruction && !hasFiles {
			return errors.New("instruction 与 files 至少提供一项")
		}
		return nil
	}
}

func flagsTodoVersioned(name string) func() (*baseFlags, func(*baseFlags, map[string]any) error) {
	return func() (*baseFlags, func(*baseFlags, map[string]any) error) {
		b := newFlagSet(name)
		var taskID, expectedVersion string
		b.fs.StringVar(&taskID, "task-id", "", "")
		b.fs.StringVar(&expectedVersion, "expected-version", "", "")
		return b, func(b *baseFlags, out map[string]any) error {
			if b.set("task-id") {
				out["task_id"] = taskID
			}
			if b.set("expected-version") {
				out["expected_version"] = expectedVersion
			}
			if err := requireString(out, "task_id"); err != nil {
				return err
			}
			return requireString(out, "expected_version")
		}
	}
}
