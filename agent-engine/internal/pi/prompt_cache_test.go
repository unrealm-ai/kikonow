package pi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	turn1Blocks := textBlocks(reqs[0].Messages[len(reqs[0].Messages)-1].Content)
	if len(turn1Blocks) != 2 || !strings.Contains(turn1Blocks[0], "2026-12-21T23:05+08:00") || turn1Blocks[1] != "turn one body" {
		t.Fatalf("turn 1 user message blocks mismatch: %#v", turn1Blocks)
	}
	// On turn 2, historical turn 1 user message must have no clock, while current turn 2 carries clock 2.
	histBlocks := textBlocks(reqs[1].Messages[1].Content)
	if len(histBlocks) != 1 || strings.Contains(histBlocks[0], "本轮平台时间：") || histBlocks[0] != "turn one body" {
		t.Fatalf("historical user message mutated or kept stale clock: %#v", histBlocks)
	}
	turn2Blocks := textBlocks(reqs[1].Messages[len(reqs[1].Messages)-1].Content)
	if len(turn2Blocks) != 2 || !strings.Contains(turn2Blocks[0], "2026-12-21T23:06+08:00") || strings.Contains(turn2Blocks[0], "2026-12-21T23:05+08:00") || turn2Blocks[1] != "turn two body" {
		t.Fatalf("turn 2 user message blocks mismatch: %#v", turn2Blocks)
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
