package claudecode

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
)

func TestArgsPreserveNativeSystemPromptWithStrictIsolation(t *testing.T) {
	c := New(Config{
		Model:       "claude-sonnet-4-6",
		ID:          sessionID,
		Instruction: "KIKO employee policy",
		Servers: map[string]Server{
			"builtin": {Type: "http", URL: "http://127.0.0.1:41234/mcp/builtin"},
		},
		Tools: []string{"mcp__builtin__Read"},
	})
	dir := t.TempDir()
	args, err := c.args(dir)
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(args, "--bare") {
		t.Fatalf("args must not pass --bare (it strips Claude Code's native system prompt): %v", args)
	}
	if slices.Contains(args, "--system-prompt-file") || slices.Contains(args, "--system-prompt") {
		t.Fatalf("args must append instead of replacing Claude Code's native system prompt: %v", args)
	}
	wantPairs := [][2]string{
		{"--tools", ""},
		{"--permission-mode", "dontAsk"},
		{"--setting-sources", ""},
		{"--append-system-prompt-file", filepath.Join(dir, "system.md")},
		{"--system-prompt-snapshot", "off"},
	}
	for _, pair := range wantPairs {
		idx := slices.Index(args, pair[0])
		if idx < 0 || idx+1 >= len(args) || args[idx+1] != pair[1] {
			t.Fatalf("missing required flag pair %q %q in %v", pair[0], pair[1], args)
		}
	}
	for _, flag := range []string{"--disable-slash-commands", "--strict-mcp-config", "--exclude-dynamic-system-prompt-sections"} {
		if !slices.Contains(args, flag) {
			t.Fatalf("missing required isolation/cache flag %q in %v", flag, args)
		}
	}
	raw, err := os.ReadFile(filepath.Join(dir, "system.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "KIKO employee policy" {
		t.Fatalf("system.md = %q, want static instruction", string(raw))
	}
}

type noopSteering struct{}

func (noopSteering) Available() bool { return true }
func (noopSteering) Hold() func()    { return func() {} }

func TestTurnReminderKeepsSystemFileStaticAndUserEventClean(t *testing.T) {
	dir := t.TempDir()
	captureArgs := filepath.Join(dir, "args.txt")
	captureSys := filepath.Join(dir, "captured-system.md")
	captureStdin := filepath.Join(dir, "stdin.jsonl")
	script := filepath.Join(dir, "fake-claude.sh")
	body := `#!/bin/sh
printf '%s\n' "$@" > ` + captureArgs + `
sysfile=""
prev=""
for arg in "$@"; do
  if [ "$prev" = "--append-system-prompt-file" ]; then
    sysfile="$arg"
  fi
  prev="$arg"
done
if [ -n "$sysfile" ]; then
  cp "$sysfile" ` + captureSys + `
fi
IFS= read -r line
printf '%s\n' "$line" > ` + captureStdin + `
printf '%s\n' '{"type":"stream_event","event":{"type":"message_start"}}'
printf '%s\n' '{"type":"assistant","message":{"id":"m1","stop_reason":"end_turn","content":[{"type":"text","text":"OK"}]}}'
printf '%s\n' '{"type":"result","subtype":"success","is_error":false,"stop_reason":"end_turn","result":"OK"}'
`
	if err := os.WriteFile(script, []byte(body), 0700); err != nil {
		t.Fatal(err)
	}
	const staticPolicy = "STATIC_KIKO_POLICY"
	const reminder = "<system-reminder>\n本轮平台时间：2026-12-21T23:10+08:00（会话定时默认时区 Asia/Shanghai）。\n</system-reminder>"
	const userPrompt = "明天上午提醒我核对账单"
	c := New(Config{
		Command:      script,
		Work:         dir,
		Home:         dir,
		State:        dir,
		Scratch:      dir,
		Model:        "claude-sonnet-4-6",
		ID:           sessionID,
		Instruction:  staticPolicy,
		TurnReminder: reminder,
		ToolSteering: noopSteering{},
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var userEvents []string
	ans, err := c.RunTurn(ctx, userPrompt, nil, func(e harness.Event) {
		if e.Kind == harness.UserMessage {
			userEvents = append(userEvents, e.Text)
		}
	})
	if err != nil || ans != "OK" {
		t.Fatalf("RunTurn: answer=%q err=%v", ans, err)
	}
	gotSys, err := os.ReadFile(captureSys)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotSys) != staticPolicy || strings.Contains(string(gotSys), "<system-reminder>") {
		t.Fatalf("system.md must remain static without turn reminders: %q", string(gotSys))
	}
	gotStdin, err := os.ReadFile(captureStdin)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Type    string `json:"type"`
		Message struct {
			Role    string `json:"role"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(gotStdin, &wire); err != nil {
		t.Fatalf("invalid stream-json stdin %q: %v", string(gotStdin), err)
	}
	if wire.Type != "user" || wire.Message.Role != "user" || len(wire.Message.Content) != 2 ||
		wire.Message.Content[0].Text != reminder || wire.Message.Content[1].Text != userPrompt {
		t.Fatalf("unexpected wire user payload: %+v", wire)
	}
	if len(userEvents) != 1 || userEvents[0] != userPrompt {
		t.Fatalf("emitted UserMessage leaked reminder: %v", userEvents)
	}
}
