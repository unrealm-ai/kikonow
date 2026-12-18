package client

import (
	"io"
	"slices"
	"strings"

	"github.com/unrealm-ai/kikoteam/backend/cli/client/docs"
)

var docCatalog = docs.MustLoad()

type helpContext struct {
	scopes []string
	mode   string
}

func (h helpContext) view() docs.View {
	return docs.View{
		EmployeeSelfOnly: slices.Contains(h.scopes, "employee_self") && !slices.Contains(h.scopes, "employee_full"),
		TaskMode:         h.mode == "task",
	}
}

func scopeAllowed(required, active []string) bool {
	if len(active) == 0 || len(required) == 0 {
		return true
	}
	for _, r := range required {
		if slices.Contains(active, r) {
			return true
		}
	}
	return false
}

func actionVisible(a commandSpec, hctx helpContext, showAll bool) bool {
	if showAll {
		return true
	}
	if len(hctx.scopes) > 0 && !scopeAllowed(a.scopes, hctx.scopes) {
		return false
	}
	if hctx.mode == "task" && a.chatOnly {
		return false
	}
	return true
}

func printRootHelp(w io.Writer, groups []groupSpec, hctx helpContext, showAll bool) {
	writeLine(w, "kiko — KIKO 平台受管业务 CLI")
	writeLine(w, "")
	writeLine(w, "用法:")
	writeLine(w, "  kiko <命令组> <子命令> [参数]")
	writeLine(w, "  kiko <命令组> --help")
	writeLine(w, "  kiko <命令组> <子命令> --help")
	writeLine(w, "")
	writeLine(w, "通用约定:")
	writeLine(w, "  - 所有子命令均支持 `--json '<JSON>'` 或 `--input-file <路径|->` 传完整 JSON 参数，并可用具名 --flag 覆盖。")
	writeLine(w, "  - 含长文本、多行正文或嵌套 JSON 时优先使用 `--input-file - <<'EOF'`，避免 shell 引号转义错误。")
	writeLine(w, "  - stdout 输出 JSON 结果，stderr 输出错误；退出码: 0 成功 | 2 参数错误/无权限/业务拒绝 | 1 传输或服务暂不可用。")
	writeLine(w, "")
	if len(hctx.scopes) > 0 && !showAll {
		writeLine(w, "本轮已授权命令组:")
	} else {
		writeLine(w, "可用命令组:")
	}
	for _, g := range groups {
		if !showAll && len(hctx.scopes) > 0 && !scopeAllowed(g.scopes, hctx.scopes) {
			continue
		}
		var names []string
		for _, a := range g.actions {
			if actionVisible(a, hctx, showAll) {
				names = append(names, a.action)
			}
		}
		if len(names) == 0 {
			continue
		}
		summary := ""
		if gdoc, ok := docCatalog.Group(g.name); ok {
			summary = gdoc.Summary
		}
		writef(w, "  %-14s %s（子命令: %s）\n", g.name, summary, strings.Join(names, ", "))
	}
	writeLine(w, "")
	writeLine(w, "运行 `kiko <命令组> --help` 或 `kiko <命令组> <子命令> --help` 查看完整规则、字段约束与示例。")
}

func printGroupHelp(w io.Writer, g groupSpec, hctx helpContext) {
	gdoc, _ := docCatalog.Group(g.name)
	writef(w, "kiko %s — %s\n\n用法:\n  kiko %s <子命令> [参数]\n", g.name, gdoc.Summary, g.name)
	if gdoc.Workflow != "" {
		writef(w, "\n常用流程:\n  %s\n", gdoc.Workflow)
	}
	writeLine(w, "\n子命令:")
	view := hctx.view()
	for _, a := range g.actions {
		if !actionVisible(a, hctx, false) {
			continue
		}
		summary := ""
		if adoc, ok := docCatalog.Action(g.name, a.action); ok {
			summary = adoc.Project(view).Summary
		}
		writef(w, "  %-16s %s\n", a.action, summary)
	}
	writef(w, "\n运行 `kiko %s <子命令> --help` 查看完整业务规则、参数约束、嵌套结构与示例。\n", g.name)
}

func printActionHelp(w io.Writer, cmd commandSpec, hctx helpContext) {
	adoc, ok := docCatalog.Action(cmd.group, cmd.action)
	if !ok {
		writef(w, "kiko %s %s\n", cmd.group, cmd.action)
		return
	}
	doc := adoc.Project(hctx.view())
	writef(w, "kiko %s %s — %s\n", cmd.group, cmd.action, doc.Summary)

	if doc.Description != "" {
		writeLine(w, "\n说明与规则:")
		writeIndented(w, doc.Description, "  ")
	}

	if len(doc.Usage) > 0 {
		writeLine(w, "\n用法:")
		for _, line := range doc.Usage {
			writef(w, "  %s\n", line)
		}
	}

	if len(doc.Fields) > 0 {
		writeLine(w, "\n参数 (支持 --flag 与 JSON 同名字段混用，--flag 优先级高于 --json/--input-file):")
		for _, f := range doc.Fields {
			writef(w, "  --%s (%s)\n", f.Flag, formatFieldMeta(f))
			writeIndented(w, f.Description, "      ")
		}
	}

	if len(doc.Nested) > 0 {
		writeLine(w, "\n嵌套结构:")
		for i, n := range doc.Nested {
			if i > 0 {
				writeLine(w, "")
			}
			writef(w, "  %s:\n", n.Title)
			for _, nf := range n.Fields {
				writef(w, "    - %s (%s): %s\n", nf.Name, nf.Spec, nf.Description)
			}
		}
	}

	if len(doc.Examples) > 0 {
		if doc.ExamplesHint != "" {
			writef(w, "\n示例 (%s):\n", doc.ExamplesHint)
		} else {
			writeLine(w, "\n示例:")
		}
		for i, ex := range doc.Examples {
			if i > 0 {
				writeLine(w, "")
			}
			if ex.Label != "" {
				writef(w, "  # %s\n", ex.Label)
			}
			writeIndented(w, ex.Command, "  ")
		}
	}

	if doc.OutputHint != "" {
		writeLine(w, "\n输出与退出码:")
		writeIndented(w, doc.OutputHint, "  ")
	}
}

func printUsageError(w io.Writer, cmd commandSpec, hctx helpContext, err error) {
	writef(w, "参数错误: %s\n", err.Error())
	if adoc, ok := docCatalog.Action(cmd.group, cmd.action); ok {
		doc := adoc.Project(hctx.view())
		if len(doc.Usage) > 0 {
			writeLine(w, "\n用法:")
			for _, line := range doc.Usage {
				writef(w, "  %s\n", line)
			}
		}
	}
	writef(w, "\n运行 `kiko %s %s --help` 查看完整规则、字段约束与示例。\n", cmd.group, cmd.action)
}

func formatFieldMeta(f docs.FieldDoc) string {
	parts := make([]string, 0, 4)
	if f.JSONKey != "" {
		parts = append(parts, "JSON: "+f.JSONKey)
	}
	if f.Type != "" {
		parts = append(parts, f.Type)
	}
	if f.Required {
		parts = append(parts, "必填")
	} else {
		parts = append(parts, "可选")
	}
	if f.Constraints != "" {
		parts = append(parts, f.Constraints)
	}
	return strings.Join(parts, ", ")
}

func writeIndented(w io.Writer, text, prefix string) {
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		if line == "" {
			writeLine(w, "")
			continue
		}
		writef(w, "%s%s\n", prefix, line)
	}
}
