package repository

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	mr "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func TestModelContextWindowDiscoveryPersistenceAndHarnessConfig(t *testing.T) {
	f := modelProxyFixture(t)
	ctx := t.Context()

	var modelsStatus atomic.Int32
	var modelsBody atomic.Value
	var metadataRequests atomic.Int32
	modelsStatus.Store(http.StatusOK)
	modelsBody.Store(`{"data":[{"id":"actual","context_length":256000}]}`)

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer supplier-only" && r.Header.Get("X-Api-Key") != "supplier-only" {
			t.Error("missing upstream credential")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/v1/models" {
			metadataRequests.Add(1)
			if r.URL.RawQuery == "client_version=pi" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(int(modelsStatus.Load()))
			if _, err := io.WriteString(w, modelsBody.Load().(string)); err != nil {
				t.Error(err)
			}
			return
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if body["stream"] == true {
			w.Header().Set("Content-Type", "text/event-stream")
			writeFixture(t, w, "data: {\"id\":\"fixture\",\"object\":\"chat.completion.chunk\",\"model\":\"actual\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":\"OK\"},\"finish_reason\":null}]}\n\n")
			writeFixture(t, w, "data: {\"id\":\"fixture\",\"object\":\"chat.completion.chunk\",\"model\":\"actual\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
			writeFixture(t, w, "data: {\"id\":\"fixture\",\"object\":\"chat.completion.chunk\",\"model\":\"actual\",\"choices\":[],\"usage\":{\"prompt_tokens\":5,\"completion_tokens\":3}}\n\n")
			writeFixture(t, w, "data: [DONE]\n\n")
			return
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Error(err)
			return
		}
		if strings.Contains(string(raw), "base64,") {
			w.WriteHeader(http.StatusBadRequest)
			if _, err := io.WriteString(w, `{"error":{"code":"vision_not_supported"}}`); err != nil {
				t.Error(err)
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"OK"}}]}`); err != nil {
			t.Error(err)
		}
	}))
	defer provider.Close()

	admin := proxyBrowserClient(t)
	actor, workspace := f.register(t, admin, "ctxwin-admin@example.test")
	base := "/workspaces/" + workspace
	store := &mr.Store{DB: f.db, SnapshotCapabilities: SnapshotCapabilities, EnsureAssistantModelKey: f.secrets.EnsureKey}

	harnessContextWindow := func(sessionID string) int {
		t.Helper()
		engineID := service.NewID()
		assignmentID := service.NewID()
		turnID := service.NewID()
		if err := store.RegisterEngine(ctx, manager.Engine{ID: engineID, HostID: "ctxwin", Endpoint: "http://127.0.0.1:1", Capacity: 4}); err != nil {
			t.Fatal(err)
		}
		var inputID string
		if err := f.db.QueryRowContext(ctx, `SELECT initial_input_id FROM manager_sessions WHERE id=$1`, sessionID).Scan(&inputID); err != nil {
			t.Fatal(err)
		}
		reviewExec(t, f.db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status) VALUES($1,$2,$3,$4,1,$5,1,'running')`, turnID, workspace, sessionID, inputID, assignmentID)
		reviewExec(t, f.db, `UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, inputID, turnID)
		reviewExec(t, f.db, `UPDATE manager_sessions SET active_turn_id=$2,engine_id=$3,assignment_id=$4,generation=1 WHERE id=$1`, sessionID, turnID, engineID, assignmentID)
		q := url.Values{"engine_id": {engineID}, "assignment_id": {assignmentID}, "generation": {"1"}, "input_id": {inputID}}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.server.URL+"/api/internal/v1/sessions/"+sessionID+"/harness-config?"+q.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+f.engineToken)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close() //nolint:errcheck // Body read below.
		raw, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("harness-config status=%d body=%s err=%v", resp.StatusCode, raw, err)
		}
		var cfg manager.HarnessConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		return cfg.Configuration.ContextWindow
	}

	// 1. Admin manual context_window configuration is rejected on both workspace and official endpoints.
	f.api(t, admin, "POST", base+"/model-profiles/test", map[string]any{
		"name": "Manual", "protocol": "chat_completions", "base_url": provider.URL + "/v1", "model_id": "actual", "api_key": "supplier-only", "context_window": 999999,
	}, "", http.StatusBadRequest)
	f.api(t, admin, "POST", "/platform-models/test", map[string]any{
		"name": "Manual Official", "protocol": "chat_completions", "base_url": provider.URL + "/v1", "upstream_model_id": "actual", "api_key": "supplier-only", "context_window": 999999,
	}, "", http.StatusBadRequest)

	// 2. Workspace model with discovered context_window=256000 persists across Change and reaches HarnessConfig.
	wsReq := map[string]any{"name": "Workspace 256K", "protocol": "chat_completions", "base_url": provider.URL + "/v1", "model_id": "actual", "api_key": "supplier-only"}
	wsTest := f.api(t, admin, "POST", base+"/model-profiles/test", wsReq, "", http.StatusOK)
	if wsTest["context_window"] != float64(256000) || wsTest["receipt"] == "" {
		t.Fatalf("workspace test did not discover context_window: %v", wsTest)
	}
	wsReq["test_receipt"] = wsTest["receipt"]
	wsSaved := f.api(t, admin, "POST", base+"/model-profiles", wsReq, "", http.StatusCreated)
	wsModelID := wsSaved["id"].(string)
	if wsSaved["context_window"] != float64(256000) {
		t.Fatalf("workspace save lost context_window: %v", wsSaved)
	}
	wsDefault := f.api(t, admin, "POST", base+"/model-profiles/"+wsModelID+"/set-default", map[string]any{"version": 1}, "", http.StatusOK)
	if wsDefault["context_window"] != float64(256000) {
		t.Fatalf("workspace set-default lost context_window: %v", wsDefault)
	}
	wsAgent := f.api(t, admin, "POST", base+"/agents", map[string]any{"name": "WS Agent", "model_profile_id": wsModelID}, "", http.StatusCreated)["id"].(string)
	wsConv := f.api(t, admin, "POST", base+"/conversations", map[string]any{"agent_id": wsAgent}, "", http.StatusCreated)["id"].(string)
	wsSession := f.api(t, admin, "POST", base+"/sessions", map[string]any{"conversation_id": wsConv, "mode": "chat", "input": map[string]string{"text": "hi"}}, "ws-ctxwin", http.StatusCreated)["id"].(string)
	if got := harnessContextWindow(wsSession); got != 256000 {
		t.Fatalf("workspace HarnessConfig context_window = %d, want 256000", got)
	}

	// 3. Official models keep the legacy receipt format, and saving reads verified metadata from the upstream.
	modelsBody.Store(`{"data":[{"id":"actual","context_window":128000}]}`)
	offReq := map[string]any{
		"name": "Official 1M", "protocol": "chat_completions", "base_url": provider.URL + "/v1", "upstream_model_id": "actual", "api_key": "supplier-only",
		"prices": map[string]any{"input": "1000000", "output": "1000000", "cache_read": "0", "cache_write": "0"}, "enabled": true,
	}
	offTest := f.api(t, admin, "POST", "/platform-models/test", offReq, "", http.StatusOK)
	receipt, _ := offTest["receipt"].(string)
	stamp, signature, ok := strings.Cut(receipt, ".")
	legacy := legacyOfficialCreateReceipt(f.secrets.Root, actor, provider.URL+"/v1", stamp)
	if offTest["context_window"] != float64(128000) || !ok || receipt != legacy {
		t.Fatalf("official test must return a discovered window and a legacy-compatible receipt: %v", offTest)
	}
	offReq["test_receipt"] = stamp + ".999999." + signature
	before := metadataRequests.Load()
	f.api(t, admin, "POST", "/platform-models", offReq, "", http.StatusConflict)
	if metadataRequests.Load() != before {
		t.Fatal("invalid receipt must fail before doing another metadata lookup")
	}

	modelsBody.Store(`{"data":[{"id":"actual","context_window":1000000}]}`)
	offReq["test_receipt"] = legacy
	offSaved := f.api(t, admin, "POST", "/platform-models", offReq, "", http.StatusCreated)
	offModelID := offSaved["id"].(string)
	if offSaved["context_window"] != float64(1000000) {
		t.Fatalf("official save lost context_window: %v", offSaved)
	}
	offRenamed := f.api(t, admin, "PATCH", "/platform-models/"+offModelID, map[string]any{"version": 1, "name": "Official 1M Renamed"}, "", http.StatusOK)
	if offRenamed["context_window"] != float64(1000000) {
		t.Fatalf("official non-connection PATCH lost context_window: %v", offRenamed)
	}
	offAgent := f.api(t, admin, "POST", base+"/agents", map[string]any{"name": "Official Agent", "platform_model_id": offModelID}, "", http.StatusCreated)["id"].(string)
	offConv := f.api(t, admin, "POST", base+"/conversations", map[string]any{"agent_id": offAgent}, "", http.StatusCreated)["id"].(string)
	offSession := f.api(t, admin, "POST", base+"/sessions", map[string]any{"conversation_id": offConv, "mode": "chat", "input": map[string]string{"text": "hi"}}, "off-ctxwin", http.StatusCreated)["id"].(string)
	if got := harnessContextWindow(offSession); got != 1000000 {
		t.Fatalf("official HarnessConfig context_window = %d, want 1000000", got)
	}

	// 4. Failed metadata lookup preserves the window of an unchanged official connection.
	modelsStatus.Store(http.StatusInternalServerError)
	modelsBody.Store(`upstream models unavailable`)
	retest := f.api(t, admin, "POST", "/platform-models/test", map[string]any{"id": offModelID, "version": offRenamed["version"]}, "", http.StatusOK)
	refreshed := f.api(t, admin, "PATCH", "/platform-models/"+offModelID, map[string]any{"version": offRenamed["version"], "test_receipt": retest["receipt"]}, "", http.StatusOK)
	if refreshed["context_window"] != float64(1000000) {
		t.Fatalf("failed metadata refresh erased the existing context window: %v", refreshed)
	}

	// 5. A new model still validates and uses the runtime fallback when metadata is unavailable.
	wsFallbackReq := map[string]any{"name": "Workspace Fallback", "protocol": "chat_completions", "base_url": provider.URL + "/v1", "model_id": "actual", "api_key": "supplier-only"}
	wsFallbackTest := f.api(t, admin, "POST", base+"/model-profiles/test", wsFallbackReq, "", http.StatusOK)
	if _, has := wsFallbackTest["context_window"]; has || wsFallbackTest["receipt"] == "" {
		t.Fatalf("workspace fallback test unexpected result: %v", wsFallbackTest)
	}
	wsFallbackReq["test_receipt"] = wsFallbackTest["receipt"]
	wsFallbackSaved := f.api(t, admin, "POST", base+"/model-profiles", wsFallbackReq, "", http.StatusCreated)
	if _, has := wsFallbackSaved["context_window"]; has {
		t.Fatalf("workspace fallback save unexpectedly stored context_window: %v", wsFallbackSaved)
	}
	wsFallbackAgent := f.api(t, admin, "POST", base+"/agents", map[string]any{"name": "WS Fallback Agent", "model_profile_id": wsFallbackSaved["id"]}, "", http.StatusCreated)["id"].(string)
	wsFallbackConv := f.api(t, admin, "POST", base+"/conversations", map[string]any{"agent_id": wsFallbackAgent}, "", http.StatusCreated)["id"].(string)
	wsFallbackSession := f.api(t, admin, "POST", base+"/sessions", map[string]any{"conversation_id": wsFallbackConv, "mode": "chat", "input": map[string]string{"text": "hi"}}, "ws-fallback", http.StatusCreated)["id"].(string)
	if got := harnessContextWindow(wsFallbackSession); got != 0 {
		t.Fatalf("workspace fallback HarnessConfig context_window = %d, want 0", got)
	}

	offFallbackReq := map[string]any{
		"name": "Official Fallback", "protocol": "chat_completions", "base_url": provider.URL + "/v1", "upstream_model_id": "actual", "api_key": "supplier-only",
		"prices": map[string]any{"input": "1000000", "output": "1000000", "cache_read": "0", "cache_write": "0"}, "enabled": true,
	}
	offFallbackTest := f.api(t, admin, "POST", "/platform-models/test", offFallbackReq, "", http.StatusOK)
	fallbackReceipt, _ := offFallbackTest["receipt"].(string)
	if _, has := offFallbackTest["context_window"]; has || strings.Count(fallbackReceipt, ".") != 1 {
		t.Fatalf("official fallback test unexpected result: %v", offFallbackTest)
	}
	offFallbackReq["test_receipt"] = fallbackReceipt
	offFallbackSaved := f.api(t, admin, "POST", "/platform-models", offFallbackReq, "", http.StatusCreated)
	if _, has := offFallbackSaved["context_window"]; has {
		t.Fatalf("official fallback save unexpectedly stored context_window: %v", offFallbackSaved)
	}
	offFallbackAgent := f.api(t, admin, "POST", base+"/agents", map[string]any{"name": "Official Fallback Agent", "platform_model_id": offFallbackSaved["id"]}, "", http.StatusCreated)["id"].(string)
	offFallbackConv := f.api(t, admin, "POST", base+"/conversations", map[string]any{"agent_id": offFallbackAgent}, "", http.StatusCreated)["id"].(string)
	offFallbackSession := f.api(t, admin, "POST", base+"/sessions", map[string]any{"conversation_id": offFallbackConv, "mode": "chat", "input": map[string]string{"text": "hi"}}, "off-fallback", http.StatusCreated)["id"].(string)
	if got := harnessContextWindow(offFallbackSession); got != 0 {
		t.Fatalf("official fallback HarnessConfig context_window = %d, want 0", got)
	}
}

// Mirror the receipt format accepted by Backend before context-window discovery.
func legacyOfficialCreateReceipt(secret []byte, actor, baseURL, stamp string) string {
	var signed []byte
	for _, field := range []string{"model-proxy-test-v1", actor, "", "0", "chat_completions", baseURL, "actual", "supplier-only", stamp} {
		signed = fmt.Appendf(signed, "%d:%s", len(field), field)
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(signed)
	return stamp + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}
