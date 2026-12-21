package pi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestResolveModelMetadata(t *testing.T) {
	t.Run("exact Anthropic catalog match strips /v1", func(t *testing.T) {
		meta := resolveModelMetadata("anthropic-messages", Model{
			Protocol: "anthropic_messages",
			BaseURL:  "https://api.anthropic.com/v1",
			ID:       "claude-opus-4-6",
		})
		if !meta.Reasoning {
			t.Fatal("expected reasoning=true for claude-opus-4-6")
		}
		if meta.ThinkingLevelMap["max"] != "max" {
			t.Fatalf("unexpected thinkingLevelMap: %#v", meta.ThinkingLevelMap)
		}
		if meta.Compat["forceAdaptiveThinking"] != true {
			t.Fatalf("expected forceAdaptiveThinking=true, got %#v", meta.Compat)
		}
	})

	t.Run("exact OpenAI Responses catalog match preserves null levels and non-reasoning", func(t *testing.T) {
		gpt54 := resolveModelMetadata("openai-responses", Model{
			Protocol: "openai_responses",
			BaseURL:  "https://api.openai.com/v1",
			ID:       "gpt-5.4",
		})
		if !gpt54.Reasoning || gpt54.ThinkingLevelMap["off"] != "none" || gpt54.ThinkingLevelMap["xhigh"] != "xhigh" {
			t.Fatalf("unexpected gpt-5.4 metadata: %#v", gpt54)
		}
		if v, exists := gpt54.ThinkingLevelMap["minimal"]; !exists || v != nil {
			t.Fatalf("expected minimal:null in gpt-5.4 thinkingLevelMap, got %#v", gpt54.ThinkingLevelMap)
		}
		if v, exists := gpt54.ThinkingLevelMap["max"]; !exists || v != nil {
			t.Fatalf("expected max:null in gpt-5.4 thinkingLevelMap, got %#v", gpt54.ThinkingLevelMap)
		}

		gpt41 := resolveModelMetadata("openai-responses", Model{
			Protocol: "openai_responses",
			BaseURL:  "https://api.openai.com/v1",
			ID:       "gpt-4.1",
		})
		if gpt41.Reasoning {
			t.Fatalf("expected reasoning=false for gpt-4.1, got %#v", gpt41)
		}
	})

	t.Run("exact OpenAI Completions endpoint distinguishes DeepSeek vs Aliyun vs ZAI", func(t *testing.T) {
		ds := resolveModelMetadata("openai-completions", Model{
			Protocol: "chat_completions",
			BaseURL:  "https://api.deepseek.com",
			ID:       "deepseek-v4-pro",
		})
		if !ds.Reasoning || ds.Compat["thinkingFormat"] != "deepseek" {
			t.Fatalf("unexpected DeepSeek metadata: %#v", ds)
		}
		qwen := resolveModelMetadata("openai-completions", Model{
			Protocol: "chat_completions",
			BaseURL:  "https://token-plan.cn-beijing.maas.aliyuncs.com/compatible-mode/v1",
			ID:       "deepseek-v4-pro",
		})
		if !qwen.Reasoning || qwen.Compat["thinkingFormat"] != "qwen" {
			t.Fatalf("unexpected Aliyun DeepSeek metadata: %#v", qwen)
		}
		zai := resolveModelMetadata("openai-completions", Model{
			Protocol: "chat_completions",
			BaseURL:  "https://open.bigmodel.cn/api/coding/paas/v4",
			ID:       "glm-5.3",
		})
		if !zai.Reasoning || zai.Compat["thinkingFormat"] != "zai" {
			t.Fatalf("unexpected ZAI CN metadata: %#v", zai)
		}
		zaiGlobal := resolveModelMetadata("openai-completions", Model{
			Protocol: "chat_completions",
			BaseURL:  "https://api.z.ai/api/coding/paas/v4",
			ID:       "glm-5.2",
		})
		if !zaiGlobal.Reasoning || zaiGlobal.Compat["thinkingFormat"] != "zai" {
			t.Fatalf("unexpected ZAI global metadata: %#v", zaiGlobal)
		}
	})

	t.Run("proxied official model matches via catalog hints without leaking upstream into wire ID", func(t *testing.T) {
		meta := resolveModelMetadata("anthropic-messages", Model{
			Protocol:       "anthropic_messages",
			BaseURL:        "http://127.0.0.1:8080/model-proxy",
			ID:             "550e8400-e29b-41d4-a716-446655440000",
			CatalogBaseURL: "https://api.anthropic.com",
			CatalogModelID: "claude-opus-4-7",
		})
		if !meta.Reasoning || meta.ThinkingLevelMap["xhigh"] != "xhigh" || meta.Compat["forceAdaptiveThinking"] != true {
			t.Fatalf("unexpected proxied claude-opus-4-7 metadata: %#v", meta)
		}
	})

	t.Run("MiniMax mandatory adaptive contract sets off:null and default max", func(t *testing.T) {
		meta := resolveModelMetadata("anthropic-messages", Model{
			Protocol: "anthropic_messages",
			BaseURL:  "https://api.minimax.cn/anthropic",
			ID:       "MiniMax-M4",
		})
		if !meta.Reasoning || meta.DefaultThinkingLevel != "max" || meta.Compat["forceAdaptiveThinking"] != true {
			t.Fatalf("unexpected MiniMax-M4 metadata: %#v", meta)
		}
		if v, exists := meta.ThinkingLevelMap["off"]; !exists || v != nil {
			t.Fatalf("expected off:null for MiniMax-M4, got %#v", meta.ThinkingLevelMap)
		}
	})

	t.Run("third-party relay inherits portable thinking metadata for Anthropic/Responses only", func(t *testing.T) {
		relayClaude := resolveModelMetadata("anthropic-messages", Model{
			Protocol: "anthropic_messages",
			BaseURL:  "https://relay.example.invalid",
			ID:       "claude-opus-4-7",
		})
		if !relayClaude.Reasoning || relayClaude.Compat["forceAdaptiveThinking"] != true || relayClaude.Compat["supportsTemperature"] != false {
			t.Fatalf("unexpected relay Claude metadata: %#v", relayClaude)
		}
		if _, leaked := relayClaude.Compat["supportsStrictTools"]; leaked {
			t.Fatalf("direct-only compat leaked to third-party relay: %#v", relayClaude.Compat)
		}

		relayGPT41 := resolveModelMetadata("openai-responses", Model{
			Protocol: "openai_responses",
			BaseURL:  "https://relay.example.invalid/v1",
			ID:       "gpt-4.1",
		})
		if relayGPT41.Reasoning {
			t.Fatalf("expected relay gpt-4.1 reasoning=false, got %#v", relayGPT41)
		}

		relayDS := resolveModelMetadata("openai-completions", Model{
			Protocol: "chat_completions",
			BaseURL:  "https://relay.example.invalid/v1",
			ID:       "deepseek-v4-pro",
		})
		if relayDS.Reasoning || !relayDS.UnknownModel || relayDS.Compat["thinkingFormat"] != nil || relayDS.Compat["supportsDeveloperRole"] != false {
			t.Fatalf("unexpected relay chat_completions metadata: %#v", relayDS)
		}
	})

	t.Run("invalid Pi thinking level is rejected", func(t *testing.T) {
		cfg := Config{
			Directory:        t.TempDir(),
			RuntimeDirectory: t.TempDir(),
			Model:            Model{Protocol: "chat_completions", BaseURL: "https://example.invalid/v1", ID: "fixture"},
			ReasoningEffort:  "ultra",
		}
		if _, err := cfg.prepare(); err == nil || !strings.Contains(err.Error(), "thinking level") {
			t.Fatalf("expected invalid thinking level error, got %v", err)
		}
	})
}

func TestNativePiThinkingPayloadsAndClamping(t *testing.T) {
	t.Run("Anthropic adaptive thinking honors default, max, off, and chat mode", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name             string
			chat             bool
			effort           string
			wantThinkingType string
			wantEffort       string
		}{
			{"task_default", false, "", "disabled", ""},
			{"chat_default", true, "", "disabled", ""},
			{"task_medium", false, "medium", "adaptive", "medium"},
			{"chat_high", true, "high", "adaptive", "high"},
			{"task_max", false, "max", "adaptive", "max"},
			{"task_off", false, "off", "disabled", ""},
		} {
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				reqCh := make(chan map[string]any, 1)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					select {
					case reqCh <- body:
					default:
					}
					writeAnthropicSSE(t, w)
				}))
				defer srv.Close()

				cfg := upstreamConfig(t, srv.URL)
				cfg.Chat = tc.chat
				cfg.ReasoningEffort = tc.effort
				cfg.Model = Model{
					Protocol:       "anthropic_messages",
					BaseURL:        srv.URL,
					ID:             "550e8400-e29b-41d4-a716-446655440000",
					CatalogBaseURL: "https://api.anthropic.com",
					CatalogModelID: "claude-opus-4-6",
					Key:            "test-key",
				}
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				client, err := Start(ctx, cfg, "")
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = client.Close() }()

				if _, err := client.Prompt(ctx, "Reply OK.", nil, func(Update) {}); err != nil {
					t.Fatal(err)
				}
				body := <-reqCh
				if body["model"] != cfg.Model.ID {
					t.Fatalf("wire model = %v, want %q", body["model"], cfg.Model.ID)
				}
				thinking, _ := body["thinking"].(map[string]any)
				if thinking["type"] != tc.wantThinkingType {
					t.Fatalf("thinking = %#v, want type=%q", thinking, tc.wantThinkingType)
				}
				outputCfg, _ := body["output_config"].(map[string]any)
				gotEffort, _ := outputCfg["effort"].(string)
				if gotEffort != tc.wantEffort {
					t.Fatalf("output_config = %#v, want effort=%q", outputCfg, tc.wantEffort)
				}
			})
		}
	})

	t.Run("MiniMax-M4 contract defaults to max and clamps off to low instead of disabled", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			effort     string
			wantEffort string
		}{
			{"", "max"},
			{"off", "low"},
		} {
			t.Run("effort_"+tc.effort, func(t *testing.T) {
				t.Parallel()
				reqCh := make(chan map[string]any, 1)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					select {
					case reqCh <- body:
					default:
					}
					writeAnthropicSSE(t, w)
				}))
				defer srv.Close()

				cfg := upstreamConfig(t, srv.URL)
				cfg.ReasoningEffort = tc.effort
				cfg.Model = Model{
					Protocol:       "anthropic_messages",
					BaseURL:        srv.URL,
					ID:             "MiniMax-M4",
					CatalogBaseURL: "https://api.minimax.cn/anthropic",
					CatalogModelID: "MiniMax-M4",
					Key:            "test-key",
				}
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				client, err := Start(ctx, cfg, "")
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = client.Close() }()

				if _, err := client.Prompt(ctx, "Reply OK.", nil, func(Update) {}); err != nil {
					t.Fatal(err)
				}
				body := <-reqCh
				thinking, _ := body["thinking"].(map[string]any)
				if thinking["type"] != "adaptive" {
					t.Fatalf("MiniMax-M4 thinking = %#v, want adaptive", thinking)
				}
				outputCfg, _ := body["output_config"].(map[string]any)
				if outputCfg["effort"] != tc.wantEffort {
					t.Fatalf("MiniMax-M4 output_config = %#v, want effort=%q", outputCfg, tc.wantEffort)
				}
			})
		}
	})

	t.Run("OpenAI Responses clamps gpt-5.4 max->xhigh and omits reasoning on gpt-4.1", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			modelID    string
			effort     string
			wantEffort string
			wantAbsent bool
		}{
			{"gpt-5.4", "max", "xhigh", false},
			{"gpt-5.4", "off", "none", false},
			{"gpt-4.1", "high", "", true},
		} {
			t.Run(tc.modelID+"_"+tc.effort, func(t *testing.T) {
				t.Parallel()
				reqCh := make(chan map[string]any, 1)
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					var body map[string]any
					if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
						t.Error(err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					select {
					case reqCh <- body:
					default:
					}
					writeOpenAIResponsesSSE(t, w)
				}))
				defer srv.Close()

				cfg := upstreamConfig(t, srv.URL+"/v1")
				cfg.ReasoningEffort = tc.effort
				cfg.Model = Model{
					Protocol:       "openai_responses",
					BaseURL:        srv.URL + "/v1",
					ID:             tc.modelID,
					CatalogBaseURL: "https://api.openai.com/v1",
					CatalogModelID: tc.modelID,
					Key:            "test-key",
				}
				ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
				defer cancel()
				client, err := Start(ctx, cfg, "")
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = client.Close() }()

				if _, err := client.Prompt(ctx, "Reply OK.", nil, func(Update) {}); err != nil {
					t.Fatal(err)
				}
				body := <-reqCh
				reasoning, hasReasoning := body["reasoning"].(map[string]any)
				if tc.wantAbsent {
					if hasReasoning {
						t.Fatalf("expected no reasoning field for %s, got %#v", tc.modelID, reasoning)
					}
					return
				}
				if !hasReasoning || reasoning["effort"] != tc.wantEffort {
					t.Fatalf("%s reasoning = %#v, want effort=%q", tc.modelID, body["reasoning"], tc.wantEffort)
				}
			})
		}
	})

	t.Run("resumed Pi session applies updated thinking level on next turn", func(t *testing.T) {
		t.Parallel()
		reqCh := make(chan map[string]any, 4)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			reqCh <- body
			w.Header().Set("Content-Type", "text/event-stream")
			if _, err := fmt.Fprint(w, "data: {\"id\":\"x\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"ok\"},\"finish_reason\":null}]}\n\ndata: {\"id\":\"x\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"); err != nil {
				t.Error(err)
			}
		}))
		defer srv.Close()

		stateDir := t.TempDir()
		var sessionID string
		for _, tc := range []struct {
			effort     string
			wantEffort string
		}{
			{"low", "low"},
			{"high", "high"},
			{"", ""},
			{"off", ""},
		} {
			cfg := upstreamConfig(t, srv.URL+"/v1")
			cfg.Directory = stateDir
			cfg.ReasoningEffort = tc.effort
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			client, err := Start(ctx, cfg, sessionID)
			if err != nil {
				cancel()
				t.Fatalf("start effort=%q: %v", tc.effort, err)
			}
			sessionID = client.SessionID()
			if _, err := client.Prompt(ctx, "Turn "+tc.effort, nil, func(Update) {}); err != nil {
				_ = client.Close()
				cancel()
				t.Fatalf("prompt effort=%q: %v", tc.effort, err)
			}
			_ = client.Close()
			cancel()

			body := <-reqCh
			got, exists := body["reasoning_effort"]
			if tc.wantEffort == "" && exists || tc.wantEffort != "" && got != tc.wantEffort {
				t.Fatalf("resumed effort=%q sent reasoning_effort=%v, want %q (empty means omitted)", tc.effort, got, tc.wantEffort)
			}
		}
	})
}

func writeAnthropicSSE(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	w.Header().Set("Content-Type", "text/event-stream")
	events := []string{
		`event: message_start` + "\n" + `data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-4-6","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":5,"output_tokens":0}}}`,
		`event: content_block_start` + "\n" + `data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
		`event: content_block_delta` + "\n" + `data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"OK"}}`,
		`event: content_block_stop` + "\n" + `data: {"type":"content_block_stop","index":0}`,
		`event: message_delta` + "\n" + `data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":2}}`,
		`event: message_stop` + "\n" + `data: {"type":"message_stop"}`,
	}
	for _, ev := range events {
		if _, err := fmt.Fprint(w, ev+"\n\n"); err != nil {
			t.Error(err)
			return
		}
	}
}

func writeOpenAIResponsesSSE(t *testing.T, w http.ResponseWriter) {
	t.Helper()
	w.Header().Set("Content-Type", "text/event-stream")
	events := []string{
		`event: response.output_item.added` + "\n" + `data: {"type":"response.output_item.added","item":{"type":"message","id":"msg_1","role":"assistant","status":"in_progress","content":[]}}`,
		`event: response.content_part.added` + "\n" + `data: {"type":"response.content_part.added","part":{"type":"output_text","text":""}}`,
		`event: response.output_text.delta` + "\n" + `data: {"type":"response.output_text.delta","delta":"OK"}`,
		`event: response.output_item.done` + "\n" + `data: {"type":"response.output_item.done","item":{"type":"message","id":"msg_1","role":"assistant","status":"completed","content":[{"type":"output_text","text":"OK"}]}}`,
		`event: response.completed` + "\n" + `data: {"type":"response.completed","response":{"id":"resp_1","status":"completed","usage":{"input_tokens":5,"output_tokens":2,"total_tokens":7,"input_tokens_details":{"cached_tokens":0}}}}`,
	}
	for _, ev := range events {
		if _, err := fmt.Fprint(w, ev+"\n\n"); err != nil {
			t.Error(err)
			return
		}
	}
}
