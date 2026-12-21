package pi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
)

func TestPiConfigModelContextWindowAndFallback(t *testing.T) {
	for _, tc := range []struct {
		name              string
		chat              bool
		contextWindow     int
		wantContextWindow int
		wantMaxTokens     int
	}{
		{name: "unset falls back to hardcoded default in task", chat: false, contextWindow: 0, wantContextWindow: modelContextWindow, wantMaxTokens: taskMaxOutputTokens},
		{name: "unset falls back to hardcoded default in chat", chat: true, contextWindow: 0, wantContextWindow: modelContextWindow, wantMaxTokens: chatMaxOutputTokens},
		{name: "discovered 1M window preserved in task", chat: false, contextWindow: 1_000_000, wantContextWindow: 1_000_000, wantMaxTokens: taskMaxOutputTokens},
		{name: "discovered 128K window preserved in chat", chat: true, contextWindow: 128_000, wantContextWindow: 128_000, wantMaxTokens: chatMaxOutputTokens},
		{name: "small discovered window leaves room for input", contextWindow: 16_384, wantContextWindow: 16_384, wantMaxTokens: 8_192},
		{name: "one token window still has a positive output cap", contextWindow: 1, wantContextWindow: 1, wantMaxTokens: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{
				Directory:        t.TempDir(),
				RuntimeDirectory: t.TempDir(),
				Launcher:         filepath.Join(t.TempDir(), "scripts", "pi.sh"),
				PiCommand:        "/bin/true",
				Chat:             tc.chat,
				PlanOnly:         tc.chat, // Avoid requiring chat-compaction node_modules in unit check.
				Model: Model{
					Protocol:      "chat_completions",
					BaseURL:       "http://127.0.0.1:1/v1",
					ID:            "demo",
					ContextWindow: tc.contextWindow,
				},
			}
			if _, err := cfg.prepare(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(cfg.RuntimeDirectory, "agent", "models.json"))
			if err != nil {
				t.Fatal(err)
			}
			var native struct {
				Providers map[string]struct {
					Models []struct {
						ContextWindow int `json:"contextWindow"`
						MaxTokens     int `json:"maxTokens"`
					} `json:"models"`
				} `json:"providers"`
			}
			if err := json.Unmarshal(data, &native); err != nil {
				t.Fatal(err)
			}
			models := native.Providers["platform"].Models
			if len(models) != 1 || models[0].ContextWindow != tc.wantContextWindow || models[0].MaxTokens != tc.wantMaxTokens {
				t.Fatalf("got %+v, want contextWindow=%d maxTokens=%d", models, tc.wantContextWindow, tc.wantMaxTokens)
			}
		})
	}
}

func TestPiSmallWindowCompactionSettings(t *testing.T) {
	for _, tc := range []struct {
		name     string
		chat     bool
		planOnly bool
	}{
		{name: "task retains native default"},
		{name: "chat keeps compaction enabled", chat: true},
		{name: "plan only chat keeps compaction disabled", chat: true, planOnly: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := upstreamConfig(t, "http://127.0.0.1:1/v1")
			cfg.Chat, cfg.PlanOnly = tc.chat, tc.planOnly
			cfg.Model.ContextWindow = 16_384
			if _, err := cfg.prepare(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(cfg.RuntimeDirectory, "agent", "settings.json"))
			if err != nil {
				t.Fatal(err)
			}
			var settings struct {
				Compaction struct {
					Enabled          *bool
					ReserveTokens    int
					KeepRecentTokens int
				}
			}
			if err := json.Unmarshal(data, &settings); err != nil {
				t.Fatal(err)
			}
			compaction := settings.Compaction
			if (compaction.Enabled != nil) != tc.chat || tc.chat && *compaction.Enabled == tc.planOnly || compaction.ReserveTokens != 2_048 || compaction.KeepRecentTokens != 7_168 {
				t.Fatalf("unexpected settings for a 16K window: %s", data)
			}
		})
	}
	cfg := Config{Model: Model{ContextWindow: 200_000}}
	if settings := cfg.compactionSettings(); len(settings) != 0 {
		t.Fatalf("large task model should use native compaction defaults: %v", settings)
	}
}

func TestHarnessConfigModelPropagatesContextWindow(t *testing.T) {
	var cfg integration.HarnessConfig
	cfg.APIKey = "synthetic-key"
	cfg.Configuration.Protocol = "chat_completions"
	cfg.Configuration.BaseURL = "https://models.example/v1"
	cfg.Configuration.ModelID = "demo"
	cfg.Configuration.Vision = true
	cfg.Configuration.ContextWindow = 256_000

	m := cfg.Model()
	if m.ContextWindow != 256_000 || !m.Vision || m.ID != "demo" {
		t.Fatalf("unexpected harness model: %+v", m)
	}
}
