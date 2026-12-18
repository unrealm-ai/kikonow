package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

func TestKikoCLIChatCatalogStripsMigratedToolsAcrossHarnesses(t *testing.T) {
	w := &Worker{
		Root:     t.TempDir(),
		Backend:  &integration.Backend{URL: "http://127.0.0.1:8080"},
		Launcher: "/tmp/engine/scripts/pi.sh",
	}
	work := repository.Work{
		Assignment:     repository.Assignment{SessionID: "11111111-1111-4111-8111-111111111111"},
		WorkspaceID:    "22222222-2222-4222-8222-222222222222",
		AgentID:        "33333333-3333-4333-8333-333333333333",
		ConversationID: "44444444-4444-4444-8444-444444444444",
		Mode:           "chat",
	}
	turn := repository.Turn{
		ID:    "55555555-5555-4555-8555-555555555555",
		Input: repository.Input{ID: "66666666-6666-4666-8666-666666666666"},
	}

	// Private chat with KikoCLICatalog: only reply_with_files & task_card_start_sub_session remain on task_delegation;
	// migrated MCP servers (group_history, employee_management, image/video, xiaohongshu) are not registered.
	cfg := integration.HarnessConfig{
		SessionID:                  work.SessionID,
		WorkspaceID:                work.WorkspaceID,
		AgentID:                    work.AgentID,
		ConversationID:             work.ConversationID,
		Mode:                       "chat",
		ChatExecution:              true,
		FixedChatCatalog:           true,
		ChatCatalogTaskCards:       true,
		KikoCLIScopes:              []string{"schedule", "todo", "employee_self"},
		KikoCLIGrant:               "grant.sig",
		DelegationToken:            "del-token",
		ChatDelegationCatalogToken: "cat-token",
		CardToken:                  "card-token",
		TaskProgressToken:          "prog-token",
		WorkMCPToken:               "work-token",
	}
	prepared, _, err := w.prepareConfiguration(context.Background(), work, turn, cfg, integration.Endpoint{URL: "http://127.0.0.1:9999/mcp", Token: "tok", LocalCatalog: true})
	if err != nil {
		t.Fatal(err)
	}
	del, ok := prepared.ChatMCP["task_delegation"]
	if !ok {
		t.Fatal("expected task_delegation server for private chat")
	}
	if !strings.Contains(del.Revision, "+kiko-cli-v1") {
		t.Fatalf("expected kiko-cli revision marker, got %q", del.Revision)
	}
	for _, migrated := range []string{"task_card_todo_list", "task_card_todo_create", "task_card_schedule_list", "task_card_schedule_create", "get_trigger_run_result"} {
		if _, present := del.ToolExposure[migrated]; present {
			t.Fatalf("migrated tool %q must not be exposed on task_delegation MCP", migrated)
		}
	}
	for _, kept := range []string{"reply_with_files", "send_task_detail_link", "task_card_start_sub_session"} {
		if del.ToolExposure[kept] != "direct" {
			t.Fatalf("expected core tool %q to remain direct on task_delegation MCP", kept)
		}
	}
	for _, absentServer := range []string{"group_history", "image_generation", "video_generation", "xiaohongshu"} {
		if _, present := prepared.ChatMCP[absentServer]; present {
			t.Fatalf("migrated server %q must not be mounted in ChatMCP", absentServer)
		}
	}
	if cfg.CLIWindow().KikoGrant != "grant.sig" {
		t.Fatalf("expected KikoGrant in CLIWindow, got %+v", cfg.CLIWindow())
	}

	// Verify Codex/Claude Code labServers projection also only lists core delegation tools.
	servers := labServers(prepared.SessionConfig, integration.Endpoint{URL: "http://127.0.0.1:9999/mcp", Token: "tok"}, w.Backend.URL, true)
	codexDel, ok := servers["task_delegation"]
	if !ok {
		t.Fatal("expected task_delegation in Codex/CC servers")
	}
	wantCodexDel := []string{"reply_with_files", "send_task_detail_link", "task_card_start_sub_session"}
	if !slices.Equal(codexDel.Tools, wantCodexDel) {
		t.Fatalf("codex task_delegation tools=%v, want %v", codexDel.Tools, wantCodexDel)
	}
	if _, ok := servers["builtin"]; !ok {
		t.Fatal("expected runner builtin MCP tools to remain intact")
	}

	// Web group with KikoCLICatalog has no remaining delegation MCP tools -> omit task_delegation server completely.
	ch := false
	webGroupCfg := cfg
	webGroupCfg.ChatCatalogTaskCards = false
	webGroupCfg.ChatCatalogGroup = true
	webGroupCfg.ChatCatalogChannel = &ch
	webGroupPrepared, _, err := w.prepareConfiguration(context.Background(), work, turn, webGroupCfg, integration.Endpoint{})
	if err != nil {
		t.Fatal(err)
	}
	if _, present := webGroupPrepared.ChatMCP["task_delegation"]; present {
		t.Fatalf("web group with KikoCLICatalog should not register empty task_delegation MCP: %+v", webGroupPrepared.ChatMCP["task_delegation"])
	}
}

func TestPrependPathDirMovesManagedKikoBeforeShadowingEntry(t *testing.T) {
	shadowDir := t.TempDir()
	managedDir := t.TempDir()
	for _, dir := range []string{shadowDir, managedDir} {
		if err := os.WriteFile(filepath.Join(dir, "kiko"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	sep := string(os.PathListSeparator)
	// Managed dir is already in PATH, but behind a shadowing kiko binary (with trailing slash).
	original := shadowDir + sep + managedDir + string(os.PathSeparator) + sep + "/usr/bin"
	got := prependPathDir(original, managedDir)
	want := managedDir + sep + shadowDir + sep + "/usr/bin"
	if got != want {
		t.Fatalf("prependPathDir(%q, %q) = %q, want %q", original, managedDir, got, want)
	}
	t.Setenv("PATH", got)
	resolved, err := exec.LookPath("kiko")
	if err != nil {
		t.Fatal(err)
	}
	if resolved != filepath.Join(managedDir, "kiko") {
		t.Fatalf("LookPath resolved %q, want managed %q", resolved, filepath.Join(managedDir, "kiko"))
	}
	if empty := prependPathDir("", managedDir); empty != managedDir {
		t.Fatalf("empty PATH: got %q, want %q", empty, managedDir)
	}
	if unchanged := prependPathDir(original, ""); unchanged != original {
		t.Fatalf("empty dir: got %q, want %q", unchanged, original)
	}
}
