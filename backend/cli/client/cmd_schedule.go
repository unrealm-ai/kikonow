package client

import (
	"errors"
	"fmt"
	"strconv"
)

func scheduleGroup() groupSpec {
	return groupSpec{
		name:   "schedule",
		scopes: []string{"schedule"},
		actions: []commandSpec{
			{group: "schedule", action: "list", scopes: []string{"schedule"}, chatOnly: true, setupFlags: flagsScheduleList},
			{group: "schedule", action: "create", scopes: []string{"schedule"}, chatOnly: true, setupFlags: flagsScheduleCreate},
			{group: "schedule", action: "update", scopes: []string{"schedule"}, chatOnly: true, setupFlags: flagsScheduleUpdate},
			{group: "schedule", action: "cancel", scopes: []string{"schedule"}, chatOnly: true, setupFlags: flagsScheduleCancel},
		},
	}
}

func flagsScheduleList() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("schedule list")
	var id string
	b.fs.StringVar(&id, "schedule-id", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("schedule-id") {
			out["schedule_id"] = id
		}
		return nil
	}
}

func flagsScheduleCreate() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("schedule create")
	var instruction, title, schedJSON, filesJSON string
	var unused bool
	b.fs.StringVar(&instruction, "instruction", "", "")
	b.fs.StringVar(&title, "title", "", "")
	b.fs.StringVar(&schedJSON, "schedule", "", "")
	b.fs.StringVar(&filesJSON, "files", "", "")
	b.fs.BoolVar(&unused, "source-files-unused", false, "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("instruction") {
			out["instruction"] = instruction
		}
		if b.set("title") {
			out["title"] = title
		}
		if b.set("schedule") {
			val, err := decodeAny(schedJSON)
			if err != nil {
				return fmt.Errorf("--schedule JSON 解析失败: %w", err)
			}
			out["schedule"] = val
		}
		if b.set("files") {
			val, err := decodeAny(filesJSON)
			if err != nil {
				return fmt.Errorf("--files JSON 解析失败: %w", err)
			}
			out["files"] = val
		}
		if b.set("source-files-unused") {
			out["source_files_unused"] = unused
		}
		if err := requireString(out, "instruction"); err != nil {
			return err
		}
		if _, ok := out["schedule"]; !ok {
			return errors.New("缺少必填参数 schedule")
		}
		return nil
	}
}

func flagsScheduleUpdate() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("schedule update")
	var id, instruction, title, schedJSON, enabled string
	b.fs.StringVar(&id, "schedule-id", "", "")
	b.fs.StringVar(&instruction, "instruction", "", "")
	b.fs.StringVar(&title, "title", "", "")
	b.fs.StringVar(&schedJSON, "schedule", "", "")
	b.fs.StringVar(&enabled, "enabled", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("schedule-id") {
			out["schedule_id"] = id
		}
		if b.set("instruction") {
			out["instruction"] = instruction
		}
		if b.set("title") {
			out["title"] = title
		}
		if b.set("schedule") {
			val, err := decodeAny(schedJSON)
			if err != nil {
				return fmt.Errorf("--schedule JSON 解析失败: %w", err)
			}
			out["schedule"] = val
		}
		if b.set("enabled") {
			v, err := strconv.ParseBool(enabled)
			if err != nil {
				return errors.New("--enabled 必须是 true 或 false")
			}
			out["enabled"] = v
		}
		return requireString(out, "schedule_id")
	}
}

func flagsScheduleCancel() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("schedule cancel")
	var id string
	b.fs.StringVar(&id, "schedule-id", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("schedule-id") {
			out["schedule_id"] = id
		}
		return requireString(out, "schedule_id")
	}
}
