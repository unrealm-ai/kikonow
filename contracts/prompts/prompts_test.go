package prompts

import (
	"io/fs"
	"strings"
	"testing"
	"text/template"
)

func TestAnnotatedPromptTemplates(t *testing.T) {
	err := fs.WalkDir(source, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		t.Run(path, func(t *testing.T) {
			raw, err := source.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			first, text, ok := strings.Cut(string(raw), "\n")
			if !ok || !strings.HasPrefix(first, "<!-- ") || !strings.HasSuffix(first, " -->") || !strings.HasSuffix(text, "\n") {
				t.Fatal("need a one-line author comment and a formatting newline")
			}
			if strings.HasSuffix(path, ".gotmpl") {
				if _, err := template.New(path).Funcs(templateFuncs).Parse(templateBody(path)); err != nil {
					t.Fatal(err)
				}
				return
			}
			values := map[string]string{}
			for _, token := range placeholder.FindAllStringSubmatch(text, -1) {
				values[token[1]] = "数据格式：{{employee_role}}\n原文保持"
			}
			if remainder := placeholder.ReplaceAllString(text, ""); strings.Contains(remainder, "{{") || strings.Contains(remainder, "}}") {
				t.Fatal("malformed placeholder")
			}
			got := Fill(strings.TrimSuffix(path, ".md"), values)
			want := placeholder.ReplaceAllString(strings.TrimSuffix(text, "\n"), "数据格式：{{employee_role}}\n原文保持")
			if got != want {
				t.Fatal("annotation, whitespace, or data unexpectedly changed")
			}
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMissingPromptVariableFails(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("missing variable must not silently render")
		}
	}()
	Text("input/report-body")
}

func TestSuperAgentAndProjectConfirmationPoliciesRenderCleanly(t *testing.T) {
	super := SuperAgentPolicy()
	if !strings.Contains(super, "project_list") || !strings.Contains(super, "task_card_handoff") || strings.Contains(super, "<!--") {
		t.Fatalf("unexpected super agent policy: %q", super)
	}
	for _, forbidden := range []string{"task_card_submit_result", "task_card_start_sub_session"} {
		if strings.Contains(super, forbidden) {
			t.Fatalf("super agent policy must not mention %q", forbidden)
		}
	}
	confirm := ProjectWriteConfirmation()
	if !strings.Contains(confirm, "写操作前人工确认") || strings.Contains(confirm, "<!--") {
		t.Fatalf("unexpected project write confirmation policy: %q", confirm)
	}
}
