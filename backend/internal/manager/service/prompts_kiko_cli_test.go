package service

import (
	"strings"
	"testing"
)

func TestApplyHarnessPromptInjectsKikoCLIScopes(t *testing.T) {
	chat := HarnessConfig{
		Mode:               "chat",
		ChatPromptSections: true,
		KikoCLIGrant:       "signed.grant",
		KikoCLIScopes:      []string{"schedule", "todo", "employee_self", "group_history", "image"},
		Employee:           EmployeePrompt{Name: "小蓝", Role: "运营"},
	}
	ApplyHarnessPrompt(&chat)
	if chat.ChatTurnInstruction == nil {
		t.Fatal("expected ChatTurnInstruction")
	}
	got := *chat.ChatTurnInstruction
	for _, want := range []string{"kiko schedule", "kiko todo", "kiko employee get|resources|update", "kiko group-history", "kiko media", "`image`"} {
		if !strings.Contains(got, want) {
			t.Fatalf("expected %q in chat turn instruction:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"kiko xhs", "kiko space-history", "kiko trigger", "edit-image", "video", "create"} {
		if strings.Contains(got, unwanted) && unwanted != "create" {
			t.Fatalf("did not expect unauthorized %q in chat turn instruction:\n%s", unwanted, got)
		}
	}
	if strings.Contains(got, "employee list|create") {
		t.Fatalf("ordinary employee must not see assistant employee commands:\n%s", got)
	}

	task := HarnessConfig{
		Mode:          "task",
		KikoCLIGrant:  "signed.grant",
		KikoCLIScopes: []string{"employee_full", "space_history", "video", "xhs_comment", "xhs_note"},
		Employee:      EmployeePrompt{Name: "KIKO 助手"},
	}
	ApplyHarnessPrompt(&task)
	for _, want := range []string{"employee list|create|get|resources|update", "kiko space-history", "`video`", "propose-note"} {
		if !strings.Contains(task.Configuration.Instruction, want) {
			t.Fatalf("expected %q in task instruction:\n%s", want, task.Configuration.Instruction)
		}
	}
}
