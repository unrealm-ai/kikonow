package pi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
	"github.com/unrealm-ai/kikoteam/contracts/prompts"
)

func TestNativeRPCChatReminderPreservesSystemPromptCacheAndHistory(t *testing.T) {
	type wireMessage struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	}
	type wireRequest struct {
		Messages []wireMessage `json:"messages"`
	}
	var mu sync.Mutex
	var captured []wireRequest
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var req wireRequest
		if err := json.Unmarshal(raw, &req); err != nil || len(req.Messages) == 0 {
			t.Errorf("invalid fixture request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		mu.Lock()
		captured = append(captured, req)
		turn := len(captured)
		mu.Unlock()
		answer := "first ok"
		if turn > 1 {
			answer = "second ok"
		}
		writeAssistantFixtureResponse(t, w, map[string]any{"role": "assistant", "content": answer}, "stop")
	}))
	defer provider.Close()

	cfg := upstreamConfig(t, provider.URL+"/v1")
	cfg.Instruction = "STATIC_PI_CHAT_POLICY"
	cfg.HumanToolsExtension = filepath.Join(filepath.Dir(filepath.Dir(cfg.Launcher)), "extensions", "human-tools.mjs")
	clock1 := prompts.ChatClock("2026-12-21T23:05+08:00", "Asia/Shanghai")
	clock2 := prompts.ChatClock("2026-12-21T23:06+08:00", "Asia/Shanghai")
	setTurn := func(input, clock string) {
		t.Helper()
		cfg.HumanTools = HumanToolsConfig{
			Mode:        "chat",
			Input:       input,
			TurnContext: harness.TurnContext{ChatClock: clock},
		}
		if err := cfg.PrepareHumanTools(); err != nil {
			t.Fatal(err)
		}
	}
	setTurn("input-1", clock1)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	client, err := Start(ctx, cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	}()

	if _, err := client.Prompt(ctx, "turn one body", nil, func(Update) {}); err != nil {
		t.Fatal(err)
	}
	setTurn("input-2", clock2)
	if _, err := client.Prompt(ctx, "turn two body", nil, func(Update) {}); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	reqs := append([]wireRequest(nil), captured...)
	mu.Unlock()
	if len(reqs) != 2 {
		t.Fatalf("captured %d provider requests, want 2", len(reqs))
	}
	sys1, err := json.Marshal(reqs[0].Messages[0])
	if err != nil {
		t.Fatal(err)
	}
	sys2, err := json.Marshal(reqs[1].Messages[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(sys1) != string(sys2) {
		t.Fatalf("leading system prompt changed between turns:\nturn1=%s\nturn2=%s", sys1, sys2)
	}
	if strings.Contains(string(sys1), "<system-reminder>") || strings.Contains(string(sys1), "本轮平台时间：") {
		t.Fatalf("per-turn reminder leaked into leading system prompt: %s", sys1)
	}
	textBlocks := func(content any) []string {
		if s, ok := content.(string); ok {
			return []string{s}
		}
		items, _ := content.([]any)
		var out []string
		for _, item := range items {
			m, _ := item.(map[string]any)
			if m["type"] == "text" {
				t, _ := m["text"].(string)
				out = append(out, t)
			}
		}
		return out
	}
	firstTranscript := reqs[0].Messages[:len(reqs[0].Messages)-1]
	if len(firstTranscript) != 2 || !reflect.DeepEqual(textBlocks(firstTranscript[1].Content), []string{"turn one body"}) {
		t.Fatalf("first turn transcript changed: %#v", firstTranscript)
	}
	if len(reqs[1].Messages) < 4 || !reflect.DeepEqual(reqs[1].Messages[:len(firstTranscript)], firstTranscript) {
		t.Fatalf("next request rewrote the prior system or user message: %#v", reqs[1].Messages)
	}
	firstReminder := textBlocks(reqs[0].Messages[len(reqs[0].Messages)-1].Content)
	secondReminder := textBlocks(reqs[1].Messages[len(reqs[1].Messages)-1].Content)
	if len(firstReminder) != 1 || !strings.Contains(firstReminder[0], "2026-12-21T23:05+08:00") ||
		len(secondReminder) != 1 || !strings.Contains(secondReminder[0], "2026-12-21T23:06+08:00") {
		t.Fatalf("reminders must be sent separately for the current request: %#v then %#v", firstReminder, secondReminder)
	}
	secondUser := reqs[1].Messages[len(reqs[1].Messages)-2]
	if secondUser.Role != "user" || !reflect.DeepEqual(textBlocks(secondUser.Content), []string{"turn two body"}) {
		t.Fatalf("second turn user message changed: %#v", secondUser)
	}
	for _, m := range reqs[1].Messages[:len(reqs[1].Messages)-1] {
		for _, part := range textBlocks(m.Content) {
			if strings.Contains(part, "本轮平台时间：") {
				t.Fatal("historical reminder leaked into the replayed transcript")
			}
		}
	}
	// Native Pi JSONL history must persist user prompts without per-turn clocks.
	var jsonlCount int
	var seenTurnOne bool
	if err := filepath.WalkDir(cfg.Directory, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(d.Name(), ".jsonl") {
			return walkErr
		}
		jsonlCount++
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.Contains(string(raw), "本轮平台时间：") {
			t.Fatalf("per-turn clock leaked into persisted Pi JSONL %s", path)
		}
		if strings.Contains(string(raw), "turn one body") {
			seenTurnOne = true
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if jsonlCount == 0 || !seenTurnOne {
		t.Fatalf("expected persisted Pi JSONL history containing user body, count=%d seen=%t", jsonlCount, seenTurnOne)
	}
}
