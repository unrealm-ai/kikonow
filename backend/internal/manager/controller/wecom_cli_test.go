package controller

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestWecomCLIGrantRequiresAnAdmittedBinding(t *testing.T) {
	key := strings.Repeat("a", 48)
	pin := platform.ChannelPluginPin("bot-binding", 2, 4, platform.PackagePlugin{
		PluginID:  platform.ChannelDefaultBusinessPlugins("wecom")[0],
		VersionID: "version",
	})
	pin.ChannelDefault = true
	inputID := "787b07f7-dba3-4db4-883c-f9a864a01c6b"
	cfg := service.HarnessConfig{InputID: inputID, Mode: "chat", ChatExecution: true, Configuration: service.Configuration{
		Capabilities: &platform.ExecutionCapabilities{Accounts: []platform.RuntimeAccountPin{pin}},
	}}
	s := Server{EngineToken: key, Runtime: &platform.RuntimeService{Channels: &platform.ChannelService{}}}
	s.prepareWecomCLI(&cfg, service.DelegationIdentity{}, false)
	if cfg.WecomCLIGrant != "" {
		t.Fatal("grant issued to an engine without the CLI")
	}
	s.prepareWecomCLI(&cfg, service.DelegationIdentity{}, true)
	found, ok := decodeFeishuGrant(key+":wecom-cli", cfg.WecomCLIGrant, time.Now())
	if !ok || found.Identity.InputID != inputID || !matchesFeishuCLIPin(pin, found.Binding) || found.Binding.AppID != "" {
		t.Fatal("WeCom grant did not pin the admitted input and binding without exposing Bot ID")
	}
	if _, ok := decodeFeishuGrant(key, cfg.WecomCLIGrant, time.Now()); ok {
		t.Fatal("a WeCom grant must not authorize a Feishu relay")
	}
	stale := pin
	stale.Version++
	if matchesFeishuCLIPin(stale, found.Binding) {
		t.Fatal("a rotated binding matched the previous grant")
	}
	for _, state := range []struct {
		name  string
		apply func(*service.HarnessConfig)
	}{
		{"unbound", func(c *service.HarnessConfig) { c.Configuration.Capabilities = nil }},
		{"non-channel account", func(c *service.HarnessConfig) {
			copy := pin
			copy.Source = "account"
			c.Configuration.Capabilities = &platform.ExecutionCapabilities{Accounts: []platform.RuntimeAccountPin{copy}}
		}},
		{"confirmation", func(c *service.HarnessConfig) { c.ConfirmationOnly = true }},
		{"report without execution authority", func(c *service.HarnessConfig) { c.ReportOnly = true; c.Mode = "chat"; c.ChatExecution = false }},
		{"handoff", func(c *service.HarnessConfig) { c.Mode, c.WorkRole = "task", "assignee" }},
	} {
		t.Run(state.name, func(t *testing.T) {
			candidate := cfg
			candidate.WecomCLIGrant = ""
			state.apply(&candidate)
			s.prepareWecomCLI(&candidate, service.DelegationIdentity{}, true)
			if candidate.WecomCLIGrant != "" {
				t.Fatal("untrusted context received a grant")
			}
		})
	}

	req := httptest.NewRequest(http.MethodPost, "/api/internal/v1/wecom-cli/token", nil)
	req.Header.Set("Authorization", "Bearer "+encodeFeishuGrant(key, found))
	w := httptest.NewRecorder()
	s.wecomCLIRelay(w, req)
	if w.Code != http.StatusUnauthorized || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("invalid token endpoint response", w.Code)
	}
}

func TestWecomProviderRelayPreservesFileBytesAndNeverReturnsToken(t *testing.T) {
	const token = "real-provider-token-fixture"
	const grant = "synthetic-execution-grant"
	const payload = "--boundary\r\nfile-fixture"
	file := []byte("%PDF-1.4\n\x00binary\xff")
	response := file
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("Range") != "bytes=0-31" || r.Header.Get("Content-Type") != "multipart/form-data; boundary=boundary" {
			t.Error("incorrect provider request headers")
		}
		data, _ := io.ReadAll(r.Body)
		if string(data) != payload {
			t.Error("multipart altered")
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `attachment; filename="fixture.pdf"`)
		w.Header().Set("Content-Range", "bytes 0-15/16")
		w.WriteHeader(206)
		_, _ = w.Write(response)
	}))
	defer upstream.Close()
	call := func(check func([]byte) bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "http://runner.example/wecom-cli/file/upload", strings.NewReader(payload))
		r.Header.Set("Authorization", "Bearer "+grant)
		r.Header.Set("Range", "bytes=0-31")
		r.Header.Set("Content-Type", "multipart/form-data; boundary=boundary")
		w := httptest.NewRecorder()
		forwardWecomCLI(w, r, upstream.Client(), upstream.URL, token, []byte(payload), check, false)
		return w
	}
	if w := call(func(raw []byte) bool { return bytes.Equal(raw, file) }); w.Code != 206 || !bytes.Equal(w.Body.Bytes(), file) || w.Header().Get("Content-Range") != "bytes 0-15/16" {
		t.Fatal("file relay altered", w.Code, w.Body.String())
	}
	if w := call(func([]byte) bool { return false }); w.Code != 403 || bytes.Contains(w.Body.Bytes(), file) {
		t.Fatal("revoked authorization exposed bytes")
	}
	response = []byte(token)
	if w := call(nil); w.Code != 502 || strings.Contains(w.Body.String(), token) {
		t.Fatal("provider token leaked")
	}
}
