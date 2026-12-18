package client

import (
	"errors"
	"strings"
)

func groupHistoryGroup() groupSpec {
	return groupSpec{
		name:   "group-history",
		scopes: []string{"group_history"},
		actions: []commandSpec{
			{group: "group-history", action: "contexts", scopes: []string{"group_history"}, setupFlags: flagsNoArgs("group-history contexts")},
			{group: "group-history", action: "messages", scopes: []string{"group_history"}, setupFlags: flagsGroupHistoryMessages},
			{group: "group-history", action: "query", scopes: []string{"group_history"}, setupFlags: flagsGroupHistoryQuery},
		},
	}
}

func spaceHistoryGroup() groupSpec {
	return groupSpec{
		name:   "space-history",
		scopes: []string{"space_history"},
		actions: []commandSpec{
			{group: "space-history", action: "list", scopes: []string{"space_history"}, setupFlags: flagsSpaceHistoryList},
			{group: "space-history", action: "get", scopes: []string{"space_history"}, setupFlags: flagsSpaceHistoryGet},
			{group: "space-history", action: "save", scopes: []string{"space_history"}, setupFlags: flagsSpaceHistorySave},
		},
	}
}

func flagsNoArgs(name string) func() (*baseFlags, func(*baseFlags, map[string]any) error) {
	return func() (*baseFlags, func(*baseFlags, map[string]any) error) {
		return newFlagSet(name), nil
	}
}

func flagsGroupHistoryMessages() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("group-history messages")
	var ref string
	var startMS, endMS int64
	var limit int
	b.fs.StringVar(&ref, "context-ref", "", "")
	b.fs.Int64Var(&startMS, "start-ms", 0, "")
	b.fs.Int64Var(&endMS, "end-ms", 0, "")
	b.fs.IntVar(&limit, "limit", 0, "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("context-ref") {
			out["context_ref"] = ref
		}
		if b.set("start-ms") {
			out["start_ms"] = startMS
		}
		if b.set("end-ms") {
			out["end_ms"] = endMS
		}
		if b.set("limit") {
			out["limit"] = limit
		}
		return requireString(out, "context_ref")
	}
}

func flagsGroupHistoryQuery() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("group-history query")
	var queryID string
	var next bool
	b.fs.StringVar(&queryID, "query-id", "", "")
	b.fs.BoolVar(&next, "next", false, "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("query-id") {
			out["query_id"] = queryID
		}
		if b.set("next") {
			out["next"] = next
		}
		return requireString(out, "query_id")
	}
}

func flagsSpaceHistoryList() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("space-history list")
	var cursor string
	var limit int
	b.fs.StringVar(&cursor, "cursor", "", "")
	b.fs.IntVar(&limit, "limit", 0, "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("cursor") {
			out["cursor"] = cursor
		}
		if b.set("limit") {
			out["limit"] = limit
		}
		return nil
	}
}

func flagsSpaceHistoryGet() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("space-history get")
	var taskID string
	b.fs.StringVar(&taskID, "task-id", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("task-id") {
			out["task_id"] = taskID
		}
		return requireString(out, "task_id")
	}
}

func flagsSpaceHistorySave() (*baseFlags, func(*baseFlags, map[string]any) error) {
	b := newFlagSet("space-history save")
	var progress, result string
	b.fs.StringVar(&progress, "progress", "", "")
	b.fs.StringVar(&result, "result", "", "")
	return b, func(b *baseFlags, out map[string]any) error {
		if b.set("progress") {
			out["progress"] = progress
		}
		if b.set("result") {
			out["result"] = result
		}
		hasProgress := false
		if s, ok := out["progress"].(string); ok && strings.TrimSpace(s) != "" {
			hasProgress = true
		}
		hasResult := false
		if s, ok := out["result"].(string); ok && strings.TrimSpace(s) != "" {
			hasResult = true
		}
		if !hasProgress && !hasResult {
			return errors.New("progress 与 result 至少提供一项")
		}
		return nil
	}
}
