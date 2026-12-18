package client

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/cli/client/docs"
)

var retiredMCPToolNames = []string{
	"task_card_schedule_list",
	"task_card_schedule_create",
	"task_card_schedule_update",
	"task_card_schedule_cancel",
	"task_card_todo_list",
	"task_card_todo_create",
	"task_card_todo_start",
	"task_card_todo_update",
	"task_card_todo_cancel",
	"get_trigger_run_result",
	"get_employee",
	"list_employee_resources",
	"update_employee",
	"list_employees",
	"create_employee",
	"group_history_list_contexts",
	"group_history_read_messages",
	"group_history_get_query",
	"task_space_history_list_tasks",
	"task_space_history_get_task",
	"task_space_history_save_summary",
	"generate_image",
	"edit_image",
	"generate_video",
	"xhs_list_accounts",
	"xhs_propose_comment",
	"xhs_submit_comment",
	"xhs_propose_note",
	"xhs_submit_note",
}

func TestDocsContractCompletenessAndFlagAlignment(t *testing.T) {
	cat, err := docs.Load()
	if err != nil {
		t.Fatalf("load embedded docs: %v", err)
	}
	groups := allGroups()
	if len(groups) != 8 {
		t.Fatalf("expected 8 CLI groups, got %d", len(groups))
	}
	docGroups := cat.AllGroups()
	if len(docGroups) != len(groups) {
		t.Fatalf("doc group count %d != registered group count %d", len(docGroups), len(groups))
	}

	totalActions := 0
	for _, g := range groups {
		gdoc, ok := cat.Group(g.name)
		if !ok {
			t.Fatalf("missing group doc for %q", g.name)
		}
		if strings.TrimSpace(gdoc.Summary) == "" {
			t.Errorf("group %q has empty summary", g.name)
		}
		if len(gdoc.Actions) != len(g.actions) {
			t.Errorf("group %q doc actions=%d != registered actions=%d", g.name, len(gdoc.Actions), len(g.actions))
		}
		for _, cmd := range g.actions {
			totalActions++
			adoc, ok := cat.Action(cmd.group, cmd.action)
			if !ok {
				t.Fatalf("missing action doc for %s %s", cmd.group, cmd.action)
			}
			validateActionDoc(t, cmd, adoc)
		}
	}
	if totalActions != 29 {
		t.Fatalf("expected 29 migrated CLI actions, got %d", totalActions)
	}
}

func validateActionDoc(t *testing.T, cmd commandSpec, adoc docs.ActionDoc) {
	t.Helper()
	label := cmd.group + " " + cmd.action
	if strings.TrimSpace(adoc.Summary) == "" {
		t.Errorf("%s: empty summary", label)
	}
	if strings.TrimSpace(adoc.Description) == "" {
		t.Errorf("%s: empty description", label)
	}
	if len(adoc.Usage) == 0 {
		t.Errorf("%s: empty usage", label)
	}
	if strings.TrimSpace(adoc.OutputHint) == "" {
		t.Errorf("%s: empty output_hint", label)
	}
	if len(adoc.Examples) == 0 {
		t.Errorf("%s: missing examples", label)
	}

	var docFlags []string
	for _, f := range adoc.Fields {
		if strings.TrimSpace(f.Flag) == "" || strings.TrimSpace(f.Type) == "" || strings.TrimSpace(f.Description) == "" {
			t.Errorf("%s: incomplete field doc %+v", label, f)
		}
		docFlags = append(docFlags, f.Flag)
	}
	slices.Sort(docFlags)
	regFlags := cmd.registeredFlags()
	if !slices.Equal(docFlags, regFlags) {
		t.Errorf("%s: documented flags %v != registered flags %v", label, docFlags, regFlags)
	}

	for _, n := range adoc.Nested {
		if strings.TrimSpace(n.Title) == "" || len(n.Fields) == 0 {
			t.Errorf("%s: invalid nested schema %+v", label, n)
		}
		for _, nf := range n.Fields {
			if strings.TrimSpace(nf.Name) == "" || strings.TrimSpace(nf.Spec) == "" || strings.TrimSpace(nf.Description) == "" {
				t.Errorf("%s: incomplete nested field %+v", label, nf)
			}
		}
	}

	for i, ex := range adoc.Examples {
		validateExampleCommand(t, cmd, i, ex.Command)
	}
}

func validateExampleCommand(t *testing.T, cmd commandSpec, idx int, command string) {
	t.Helper()
	prefix := "kiko " + cmd.group + " " + cmd.action
	if !strings.HasPrefix(command, prefix) {
		t.Errorf("%s example #%d must start with %q, got %q", prefix, idx, prefix, command)
		return
	}
	rest := strings.TrimSpace(strings.TrimPrefix(command, prefix))
	if before, after, ok := strings.Cut(rest, "<<'EOF'\n"); ok {
		jsonBody, _, closed := strings.Cut(after, "\nEOF")
		if !closed {
			t.Errorf("%s example #%d has unterminated heredoc", prefix, idx)
			return
		}
		args := splitShellLine(strings.TrimSpace(before))
		if _, err := cmd.parse(args, strings.NewReader(jsonBody)); err != nil {
			t.Errorf("%s example #%d heredoc failed cmd.parse: %v", prefix, idx, err)
		}
		return
	}
	args := splitShellLine(rest)
	if _, err := cmd.parse(args, nil); err != nil {
		t.Errorf("%s example #%d failed cmd.parse: %v", prefix, idx, err)
	}
}

func splitShellLine(line string) []string {
	if strings.TrimSpace(line) == "" {
		return nil
	}
	var out []string
	var cur strings.Builder
	var quote rune
	for _, r := range line {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			quote = r
		case r == ' ' || r == '\t':
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteRune(r)
		}
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func TestHelpContainsNoRetiredMCPToolNames(t *testing.T) {
	groups := allGroups()
	views := []helpContext{
		{},
		{scopes: []string{"employee_self"}, mode: "chat"},
		{scopes: []string{"employee_full", "video", "image", "image_edit"}, mode: "task"},
	}

	var buf bytes.Buffer
	printRootHelp(&buf, groups, helpContext{}, true)
	assertNoRetiredNames(t, "root --help --all", buf.String())

	for _, g := range groups {
		for _, hctx := range views {
			buf.Reset()
			printGroupHelp(&buf, g, hctx)
			assertNoRetiredNames(t, g.name+" --help", buf.String())
			for _, cmd := range g.actions {
				buf.Reset()
				printActionHelp(&buf, cmd, hctx)
				assertNoRetiredNames(t, cmd.group+" "+cmd.action+" --help", buf.String())
			}
		}
	}
}

func assertNoRetiredNames(t *testing.T, label, text string) {
	t.Helper()
	for _, retired := range retiredMCPToolNames {
		if strings.Contains(text, retired) {
			t.Errorf("%s leaked retired MCP tool name %q", label, retired)
		}
	}
}

func TestActionHelpProjections(t *testing.T) {
	selfGrant := makePreviewGrant(t, []string{"employee_self"}, "chat")
	fullGrant := makePreviewGrant(t, []string{"employee_full"}, "chat")
	taskGrant := makePreviewGrant(t, []string{"video"}, "task")
	chatGrant := makePreviewGrant(t, []string{"video"}, "chat")

	lookupOf := func(grant string) func(string) (string, bool) {
		return func(key string) (string, bool) {
			if key == EnvGrant {
				return grant, true
			}
			return "", false
		}
	}

	var out, errBuf bytes.Buffer
	if code := Run([]string{"employee", "get", "--help"}, nil, &out, &errBuf, lookupOf(selfGrant), "test"); code != 0 {
		t.Fatalf("employee get --help exit %d: %s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "--employee-id") || !strings.Contains(out.String(), "仅当前员工。") {
		t.Fatalf("employee_self get --help projection wrong:\n%s", out.String())
	}

	out.Reset()
	if code := Run([]string{"employee", "resources", "--help"}, nil, &out, &errBuf, lookupOf(selfGrant), "test"); code != 0 {
		t.Fatalf("employee resources --help exit %d", code)
	}
	if strings.Contains(out.String(), "--employee-id") || strings.Contains(out.String(), "--purpose") || !strings.Contains(out.String(), "渠道私聊仍按当前员工管理权限查询") {
		t.Fatalf("employee_self resources --help projection wrong:\n%s", out.String())
	}

	out.Reset()
	if code := Run([]string{"employee", "update", "--help"}, nil, &out, &errBuf, lookupOf(selfGrant), "test"); code != 0 {
		t.Fatalf("employee update --help exit %d", code)
	}
	if strings.Contains(out.String(), "--employee-id") || !strings.Contains(out.String(), "仅当前员工。") {
		t.Fatalf("employee_self update --help projection wrong:\n%s", out.String())
	}

	out.Reset()
	if code := Run([]string{"employee", "update", "--help"}, nil, &out, &errBuf, lookupOf(fullGrant), "test"); code != 0 {
		t.Fatalf("employee_full update --help exit %d", code)
	}
	if !strings.Contains(out.String(), "--employee-id") {
		t.Fatalf("employee_full update --help should include --employee-id:\n%s", out.String())
	}

	out.Reset()
	if code := Run([]string{"media", "video", "--help"}, nil, &out, &errBuf, lookupOf(taskGrant), "test"); code != 0 {
		t.Fatalf("task media video --help exit %d", code)
	}
	if strings.Contains(out.String(), "--task-id") {
		t.Fatalf("task mode media video --help must omit --task-id:\n%s", out.String())
	}

	out.Reset()
	if code := Run([]string{"media", "video", "--help"}, nil, &out, &errBuf, lookupOf(chatGrant), "test"); code != 0 {
		t.Fatalf("chat media video --help exit %d", code)
	}
	if !strings.Contains(out.String(), "--task-id") {
		t.Fatalf("chat mode media video --help must include --task-id:\n%s", out.String())
	}
}
