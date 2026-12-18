// Package client implements the KIKO managed platform CLI (`kiko`).
// It uses only the Go standard library so it builds cleanly in both backend and
// sandbox container stages without pulling backend database dependencies.
// All model-facing help text is centrally maintained in client/docs/*.json.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type commandSpec struct {
	group      string
	action     string
	scopes     []string // Any matching scope authorizes showing this command in --help.
	chatOnly   bool
	setupFlags func() (*baseFlags, func(*baseFlags, map[string]any) error)
}

func (c commandSpec) parse(args []string, stdin io.Reader) (map[string]any, error) {
	b, apply := c.setupFlags()
	out, err := b.parse(args, stdin)
	if err != nil {
		return nil, err
	}
	if apply != nil {
		if err := apply(b, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c commandSpec) registeredFlags() []string {
	b, _ := c.setupFlags()
	return b.customFlags()
}

type groupSpec struct {
	name    string
	scopes  []string
	actions []commandSpec
}

func writeLine(w io.Writer, s string) {
	if _, err := io.WriteString(w, s+"\n"); err != nil {
		return
	}
}

func writef(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return
	}
}

// Run executes the CLI and returns the process exit code.
func Run(args []string, stdin io.Reader, stdout, stderr io.Writer, lookup func(string) (string, bool), version string) int {
	return RunWithContext(context.Background(), args, stdin, stdout, stderr, lookup, version)
}

// RunWithContext executes the CLI with an explicit context.
func RunWithContext(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, lookup func(string) (string, bool), version string) int {
	groups := allGroups()
	grant, _ := lookup(EnvGrant)
	scopes, mode := previewGrantScopes(grant)
	hctx := helpContext{scopes: scopes, mode: mode}

	if len(args) == 0 || isHelpArg(args[0]) {
		showAll := len(args) > 1 && args[1] == "--all"
		printRootHelp(stdout, groups, hctx, showAll)
		return 0
	}
	if args[0] == "--version" || args[0] == "-V" || args[0] == "version" {
		if version == "" {
			version = "dev"
		}
		writef(stdout, "kiko %s\n", version)
		return 0
	}
	groupName := args[0]
	g, ok := findGroup(groups, groupName)
	if !ok {
		writef(stderr, "未知命令组 %q。运行 `kiko --help` 查看可用命令。\n", groupName)
		return 2
	}
	rest := args[1:]
	if len(rest) == 0 || isHelpArg(rest[0]) {
		printGroupHelp(stdout, g, hctx)
		return 0
	}
	actionName := rest[0]
	cmd, ok := findAction(g, actionName)
	if !ok {
		writef(stderr, "未知子命令 %q %q。运行 `kiko %s --help` 查看可用子命令。\n", groupName, actionName, groupName)
		return 2
	}
	actionArgs := rest[1:]
	if len(actionArgs) == 1 && isHelpArg(actionArgs[0]) {
		printActionHelp(stdout, cmd, hctx)
		return 0
	}
	payload, err := cmd.parse(actionArgs, stdin)
	if errors.Is(err, errHelpRequested) {
		printActionHelp(stdout, cmd, hctx)
		return 0
	}
	if err != nil {
		printUsageError(stderr, cmd, hctx, err)
		return 2
	}
	return executeCommand(ctx, cmd, payload, lookup, stdout, stderr)
}

func executeCommand(ctx context.Context, cmd commandSpec, payload map[string]any, lookup func(string) (string, bool), stdout, stderr io.Writer) int {
	proxy, err := newProxyClient(lookup)
	if err != nil {
		writeCLIError(stderr, "cli_unauthorized", err.Error(), nil)
		return 2
	}
	raw, status, err := proxy.call(ctx, cmd.group, cmd.action, payload)
	if err != nil {
		writeCLIError(stderr, "cli_transport_failed", err.Error(), transportRecovery(cmd.group, cmd.action, payload))
		return 1
	}
	if status >= 200 && status < 300 {
		writeJSONOutput(stdout, raw)
		return 0
	}
	rejected := status >= 400 && status < 500 && status != http.StatusRequestTimeout && status != http.StatusTooManyRequests
	if len(strings.TrimSpace(string(raw))) > 0 {
		writeJSONOutput(stderr, raw)
	} else {
		var rec map[string]any
		if !rejected {
			rec = transportRecovery(cmd.group, cmd.action, payload)
		}
		writeCLIError(stderr, "cli_request_failed", fmt.Sprintf("请求失败（HTTP %d）", status), rec)
	}
	if rejected {
		return 2
	}
	return 1
}

func writeJSONOutput(w io.Writer, raw []byte) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		writeLine(w, "{}")
		return
	}
	writeLine(w, trimmed)
}

func writeCLIError(w io.Writer, code, message string, recovery map[string]any) {
	body := map[string]any{"error": map[string]string{"code": code, "message": message}}
	if len(recovery) > 0 {
		body["recovery"] = recovery
	}
	data, err := json.Marshal(body)
	if err != nil {
		writef(w, "%s: %s\n", code, message)
		return
	}
	writeLine(w, string(data))
}

// transportRecovery emits a structured unknown-outcome hint when a mutating CLI
// call fails at the proxy/network layer (e.g. response timeout after write) so
// models verify state via CLI rather than blindly retrying.
func transportRecovery(group, action string, payload map[string]any) map[string]any {
	switch group {
	case "schedule":
		switch action {
		case "create":
			return map[string]any{
				"action":       "query",
				"outcome":      "unknown",
				"tool":         "kiko schedule list",
				"instructions": "计划创建结果尚未确认（请求在传输或回包阶段中断）。先运行 `kiko schedule list` 核对当前会话的计划；无法确认前不要盲目重发或另建计划。",
			}
		case "update", "cancel":
			rec := map[string]any{
				"action":       "query",
				"outcome":      "unknown",
				"tool":         "kiko schedule list",
				"instructions": "计划变更结果尚未确认（请求在传输或回包阶段中断）。先运行 `kiko schedule list` 核对当前状态与规则；无法确认前不要盲目重试。",
			}
			if id, ok := payload["schedule_id"].(string); ok && strings.TrimSpace(id) != "" {
				rec["arguments"] = map[string]string{"schedule_id": strings.TrimSpace(id)}
			}
			return rec
		}
	case "todo":
		switch action {
		case "create":
			return map[string]any{
				"action":       "query",
				"outcome":      "unknown",
				"tool":         "kiko todo list",
				"instructions": "待办创建结果尚未确认（请求在传输或回包阶段中断）。先运行 `kiko todo list` 核对当前会话的待办；无法确认前不要盲目重发或另建待办。",
			}
		case "start", "update", "cancel":
			return map[string]any{
				"action":       "query",
				"outcome":      "unknown",
				"tool":         "kiko todo list",
				"instructions": "待办变更结果尚未确认（请求在传输或回包阶段中断）。先运行 `kiko todo list`（或使用 `task_card_get` 读取正文与版本）核对当前状态；无法确认前不要盲目重试。",
			}
		}
	case "employee":
		switch action {
		case "create":
			return map[string]any{
				"action":       "query",
				"outcome":      "unknown",
				"tool":         "kiko employee list",
				"instructions": "员工创建结果尚未确认（请求在传输或回包阶段中断）。先运行 `kiko employee list` 核对是否已创建；无法确认前不要重复创建。",
			}
		case "update":
			return map[string]any{
				"action":       "query",
				"outcome":      "unknown",
				"tool":         "kiko employee get",
				"instructions": "员工配置修改结果尚未确认（请求在传输或回包阶段中断）。先运行 `kiko employee get` 核对最新配置与版本；无法确认前不要盲目重试。",
			}
		}
	case "space-history":
		if action == "save" {
			return map[string]any{
				"action":       "query",
				"outcome":      "unknown",
				"tool":         "kiko space-history get",
				"instructions": "任务摘要保存结果尚未确认（请求在传输或回包阶段中断）。先运行 `kiko space-history get` 核对当前状态，不要盲目重发。",
			}
		}
	case "media":
		if action == "video" {
			return map[string]any{
				"action":       "reply_text",
				"outcome":      "unknown",
				"instructions": "视频请求结果尚未确认。保留原 request_key，请勿直接重跑或更换请求键重复提交。",
			}
		}
		if action == "image" || action == "edit-image" {
			return map[string]any{
				"action":       "query",
				"outcome":      "unknown",
				"tool":         "kiko media " + action,
				"instructions": "生成请求结果尚未确认（请求在传输或回包阶段中断）。如需查询或重试同一请求，请严格沿用原 request_key，切勿更换 request_key 重复创建。",
			}
		}
	case "xhs":
		if action == "submit-comment" || action == "submit-note" {
			return map[string]any{
				"action":       "reply_text",
				"outcome":      "unknown",
				"instructions": "小红书发布结果尚未确认（请求在传输或回包阶段中断）。切勿盲目重复提交或新建提案，如实说明当前待核对。",
			}
		}
	}
	return nil
}

func isHelpArg(arg string) bool {
	return arg == "--help" || arg == "-h" || arg == "help"
}

func allGroups() []groupSpec {
	return []groupSpec{
		scheduleGroup(),
		todoGroup(),
		triggerGroup(),
		employeeGroup(),
		groupHistoryGroup(),
		spaceHistoryGroup(),
		mediaGroup(),
		xhsGroup(),
	}
}

func findGroup(groups []groupSpec, name string) (groupSpec, bool) {
	for _, g := range groups {
		if g.name == name {
			return g, true
		}
	}
	return groupSpec{}, false
}

func findAction(g groupSpec, name string) (commandSpec, bool) {
	for _, a := range g.actions {
		if a.action == name {
			return a, true
		}
	}
	return commandSpec{}, false
}
