package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type dingTestTransport func(*http.Request) (*http.Response, error)

func (f dingTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

const dingTestCredential = `{"app_id":"robot-test","app_secret":"sensitive-test-app-secret"}`
const dingTestToken = "sensitive-test-access-token"

func dingTestReply(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": {"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func dingTestRuntime(key string) service.RuntimePlugin {
	return service.RuntimePlugin{
		PluginID: service.CatalogID("plugin", key),
		Endpoint: dingBusinessEndpoint,
		Headers:  map[string]string{dingBusinessHeader: dingTestCredential, "X-Injected": "unexpected"},
	}
}

func checkDingTestTokenRequest(t *testing.T, r *http.Request) {
	t.Helper()
	if r.Method != http.MethodPost || r.URL.String() != "https://api.dingtalk.com/v1.0/oauth2/accessToken" ||
		r.Header.Get("Content-Type") != "application/json" || r.Header.Get(dingAccessHeader) != "" ||
		r.Header.Get(dingBusinessHeader) != "" || r.Header.Get("X-Injected") != "" {
		t.Fatalf("unexpected token request: %s %s", r.Method, r.URL)
	}
	var credentials map[string]string
	if json.NewDecoder(r.Body).Decode(&credentials) != nil || len(credentials) != 2 ||
		credentials["appKey"] != "robot-test" || credentials["appSecret"] != "sensitive-test-app-secret" {
		t.Fatal("unexpected upstream credential fields")
	}
}

func checkDingResult(t *testing.T, raw json.RawMessage, failed bool) string {
	t.Helper()
	var out struct {
		IsError bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil || out.IsError != failed || len(out.Content) != 1 || out.Content[0].Type != "text" {
		t.Fatalf("invalid result: %s", raw)
	}
	for _, secret := range []string{"sensitive-test-app-secret", dingTestToken, "private-form-value", "sensitive-join-token", "private-user-id"} {
		if strings.Contains(out.Content[0].Text, secret) {
			t.Fatal("unexpected private data in model-visible tool result")
		}
	}
	return out.Content[0].Text
}

func TestDingTalkBusinessReadsWithApplicationCredential(t *testing.T) {
	cases := []struct {
		name, key, args, method, target, reply, want string
	}{
		{
			"dingtalk_get_approval_status", "dingtalk-approvals", `{"instance_id":"instance_123"}`, http.MethodGet,
			"https://api.dingtalk.com/v1.0/workflow/processInstances?processInstanceId=instance_123",
			`{"result":{"status":"COMPLETED","result":"agree","createTime":"2026-12-11T08:00:00Z","finishTime":"2026-12-12T08:00:00Z","title":"private-form-value","formComponentValues":[{"value":"private-form-value"}],"originatorUserId":"private-user-id"}}`,
			`{"status":"COMPLETED","result":"agree","createTime":"2026-12-11T08:00:00Z","finishTime":"2026-12-12T08:00:00Z"}`,
		},
		{
			"dingtalk_get_meeting", "dingtalk-meetings", `{"conference_id":"meeting-123"}`, http.MethodPost,
			"https://api.dingtalk.com/v1.0/conference/videoConferences/meeting-123",
			`{"confInfo":{"conferenceId":"meeting-123","title":"Demo","status":0,"confDuration":90000,"startTime":1000,"endTime":91000,"creatorId":"private-user-id","roomCode":"sensitive-join-token","externalLinkUrl":"https://meeting.dingtalk.com/app?token=sensitive-join-token"}}`,
			`{"conferenceId":"meeting-123","title":"Demo","status":0,"confDuration":90000,"startTime":1000,"endTime":91000}`,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			p := &MCPProber{Client: &http.Client{Transport: dingTestTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls == 1 {
					checkDingTestTokenRequest(t, r)
					return dingTestReply(200, `{"accessToken":"`+dingTestToken+`","expireIn":7200}`), nil
				}
				if calls != 2 || r.URL.String() != tt.target || r.Method != tt.method || r.Body != nil ||
					r.Header.Get(dingAccessHeader) != dingTestToken || r.Header.Get(dingBusinessHeader) != "" ||
					r.Header.Get("X-Injected") != "" || r.Header.Get("Authorization") != "" {
					t.Fatalf("unexpected business request: %s %s", r.Method, r.URL)
				}
				return dingTestReply(200, tt.reply), nil
			})}}
			raw, err := p.callDingTalkBusiness(context.Background(), dingTestRuntime(tt.key), tt.name, json.RawMessage(tt.args))
			if err != nil || calls != 2 {
				t.Fatalf("call failed: %v (%d requests)", err, calls)
			}
			if got := checkDingResult(t, raw, false); got != tt.want {
				t.Fatalf("projection = %s; want %s", got, tt.want)
			}
		})
	}
}

func TestDingTalkBusinessRefusesUnboundRequests(t *testing.T) {
	p := &MCPProber{Client: &http.Client{Transport: dingTestTransport(func(r *http.Request) (*http.Response, error) {
		t.Fatalf("invalid call made upstream request: %s %s", r.Method, r.URL)
		return nil, nil
	})}}
	const tool = "dingtalk_get_approval_status"
	plugin := dingTestRuntime("dingtalk-approvals")
	for _, input := range []string{
		`{}`, `null`, `["abc"]`, `{"instance_id":null}`, `{"instance_id":123}`,
		`{"instance_id":"abc","operatorId":"employee-id"}`,
		`{"instance_id":"abc","instance_id":"def"}`,
		`{"instance_id":"abc"} {}`,
		`{"instance_id":"https://example.test"}`,
		`{"instance_id":"..%2Fbad"}`,
		`{"instance_id":"` + strings.Repeat("a", 257) + `"}`,
	} {
		result, err := p.callDingTalkBusiness(context.Background(), plugin, tool, json.RawMessage(input))
		if err != nil {
			t.Fatal(err)
		}
		checkDingResult(t, result, true)
	}
	otherPlugin := dingTestRuntime("dingtalk-meetings")
	if _, err := p.callDingTalkBusiness(context.Background(), otherPlugin, tool, json.RawMessage(`{"instance_id":"abc"}`)); err == nil {
		t.Fatal("approval tool was callable from meetings plugin")
	}
	plugin.Endpoint = "https://example.test"
	if _, err := p.callDingTalkBusiness(context.Background(), plugin, tool, json.RawMessage(`{"instance_id":"abc"}`)); err == nil {
		t.Fatal("mismatched endpoint accepted")
	}
}

func TestDingTalkBusinessSanitizesErrors(t *testing.T) {
	for _, tt := range []struct {
		status int
		body   string
		want   string
	}{
		{400, `{"code":"processSetupNoPermission","message":"sensitive-test-access-token"}`, "权限"},
		{403, `{"message":"sensitive-test-access-token"}`, "权限"},
		{429, `{"message":"sensitive-test-access-token"}`, "频率"},
		{200, `{"code":"invalid","message":"sensitive-test-access-token"}`, "审批状态"},
		{200, `{"result":{"status":"COMPLETED","title":"` + strings.Repeat("x", dingBodyMax) + `"}}`, "读取上限"},
	} {
		calls := 0
		p := &MCPProber{Client: &http.Client{Transport: dingTestTransport(func(r *http.Request) (*http.Response, error) {
			calls++
			if calls == 1 {
				return dingTestReply(200, `{"accessToken":"`+dingTestToken+`","expireIn":7200}`), nil
			}
			return dingTestReply(tt.status, tt.body), nil
		})}}
		raw, err := p.callDingTalkBusiness(context.Background(), dingTestRuntime("dingtalk-approvals"),
			"dingtalk_get_approval_status", json.RawMessage(`{"instance_id":"abc"}`))
		if err != nil || calls != 2 {
			t.Fatalf("failed to receive sanitized error: %v", err)
		}
		if got := checkDingResult(t, raw, true); !strings.Contains(got, tt.want) {
			t.Fatalf("sanitized error = %q, want %q", got, tt.want)
		}
	}
}

func TestDingTalkBusinessProbeChecksTokenWithoutToolCall(t *testing.T) {
	calls := 0
	p := &MCPProber{Client: &http.Client{Transport: dingTestTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		checkDingTestTokenRequest(t, r)
		if calls == 1 {
			return dingTestReply(200, `{"accessToken":"`+dingTestToken+`","expireIn":7200}`), nil
		}
		return dingTestReply(401, `{"code":"authFailed","message":"sensitive-test-app-secret"}`), nil
	})}}
	plugin := service.Plugin{Endpoint: dingBusinessEndpoint, HeaderName: dingBusinessHeader}
	if err := p.probeDingTalkBusiness(context.Background(), plugin, dingTestCredential); err != nil {
		t.Fatal(err)
	}
	if err := p.probeDingTalkBusiness(context.Background(), plugin, dingTestCredential); err == nil || strings.Contains(err.Error(), "sensitive-test") {
		t.Fatal("expected sanitized authentication failure")
	}
	if err := p.probeDingTalkBusiness(context.Background(), plugin, `{"app_id":"bad"}`); err == nil || calls != 2 {
		t.Fatal("invalid app secret should not make another upstream request")
	}
}

func TestDingTalkBusinessDoesNotFollowTokenRedirect(t *testing.T) {
	calls := 0
	p := &MCPProber{Client: &http.Client{Transport: dingTestTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		resp := dingTestReply(http.StatusTemporaryRedirect, "")
		resp.Header.Set("Location", "https://not-dingtalk.invalid/replay")
		return resp, nil
	})}}
	plugin := service.Plugin{Endpoint: dingBusinessEndpoint, HeaderName: dingBusinessHeader}
	err := p.probeDingTalkBusiness(context.Background(), plugin, dingTestCredential)
	if err == nil || calls != 1 || strings.Contains(err.Error(), "not-dingtalk.invalid") {
		t.Fatalf("unexpected redirect behavior: %d calls, %v", calls, err)
	}
}

func TestDingTalkBusinessPersonalMCPBindsTheExactProduct(t *testing.T) {
	for code, product := range dingPersonalMCPServices {
		for _, route := range []string{"/server/", "/mserver/"} {
			endpoint := "https://mcp-gw.dingtalk.com" + route + product + "?key=mock-personal%2Bkey"
			got, recognized, err := dingPersonalMCPDestination(service.CatalogID("plugin", code), dingPersonalCatalogEndpoint, endpoint)
			if !recognized || err != nil || got != endpoint {
				t.Fatalf("official %s %s URL not accepted: %v", code, route, err)
			}
		}
	}
	const fakeKey = "sensitive-mock-key"
	docs := service.CatalogID("plugin", "dingtalk-docs")
	docPath := "/server/" + dingPersonalMCPServices["dingtalk-docs"]
	destination := "https://mcp-gw.dingtalk.com" + docPath
	for _, bad := range []string{
		destination,
		destination + "?key=",
		destination + "?key=+",
		destination + "?key=" + fakeKey + "#fragment",
		destination + "?key=" + fakeKey + "&key=another-key",
		destination + "?key=" + fakeKey + "&redirect=elsewhere.test",
		destination + "/../wiki?key=" + fakeKey,
		"https://mcp-gw.dingtalk.com/server/%77iki?key=" + fakeKey,
		"https://mcp-gw.dingtalk.com/server/wiki?key=" + fakeKey,
		"https://mcp-gw.dingtalk.com/server/fake-same-host-app?key=" + fakeKey,
		"https://mcp-gw.dingtalk.com.evil.test" + docPath + "?key=" + fakeKey,
		"https://mcp-gw.dingtalk.com:443" + docPath + "?key=" + fakeKey,
		"https://user@mcp-gw.dingtalk.com" + docPath + "?key=" + fakeKey,
		"http://mcp-gw.dingtalk.com" + docPath + "?key=" + fakeKey,
	} {
		got, recognized, err := dingPersonalMCPDestination(docs, dingPersonalCatalogEndpoint, bad)
		if !recognized || got != "" || err == nil || strings.Contains(err.Error(), fakeKey) {
			t.Fatal("invalid personal MCP URL was accepted or a secret escaped")
		}
	}
	if got, recognized, err := dingPersonalMCPDestination(docs, "https://elsewhere.test", destination+"?key="+fakeKey); !recognized || got != "" || err == nil {
		t.Fatal("noncanonical catalogue endpoint accepted")
	}
	if got, recognized, err := dingPersonalMCPDestination(service.CatalogID("plugin", "dingtalk"), dingPersonalCatalogEndpoint, "fixture"); recognized || got != "" || err != nil {
		t.Fatal("personal URL route altered the existing DingTalk to-do or generic adapter")
	}
}

func TestDingTalkBusinessPersonalMCPDiscoversAndRunsOnlyAllowedTools(t *testing.T) {
	ctx := context.Background()
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	var docs service.Plugin
	for _, resource := range catalog.Plugins {
		if resource.Key == "dingtalk-docs" {
			docs = resource.Definition()
			break
		}
	}
	if docs.ID == "" {
		t.Fatal("official DingTalk docs plugin missing")
	}
	credential := "https://mcp-gw.dingtalk.com/server/" + dingPersonalMCPServices["dingtalk-docs"] + "?key=fixture-secret"
	plugin := service.RuntimePlugin{
		PluginID: docs.ID, Endpoint: docs.Endpoint,
		Headers: connectionHeaders(docs, credential),
	}
	calls := 0
	p := &MCPProber{Client: &http.Client{Transport: dingTestTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.URL.String() != credential || req.Header.Get("X-Kiko-Connection") != "" {
			t.Fatal("request destination or credential handling is incorrect")
		}
		var frame struct {
			Method string          `json:"method"`
			ID     json.RawMessage `json:"id"`
			Params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		if err := json.NewDecoder(req.Body).Decode(&frame); err != nil {
			t.Fatal(err)
		}
		var result string
		switch frame.Method {
		case "initialize":
			result = `{"protocolVersion":"2025-03-26","capabilities":{"tools":{}}}`
		case "notifications/initialized":
			return dingTestReply(http.StatusAccepted, ""), nil
		case "tools/list":
			result = `{"tools":[{"name":"get_document_content","description":"Read an authorized document","inputSchema":{"type":"object"}},{"name":"create_document","description":"Create an authorized document","inputSchema":{"type":"object","properties":{"title":{"type":"string"}},"required":["title"]}},{"name":"update_document","description":"Update an authorized document","inputSchema":{"type":"object"}},{"name":"delete_document_block","description":"Delete","inputSchema":{"type":"object"}}]}`
		case "tools/call":
			switch frame.Params.Name {
			case "get_document_content":
				result = `{"content":[{"type":"text","text":"authorized mock document"}]}`
			case "create_document":
				if string(frame.Params.Arguments) != `{"title":"fixture"}` {
					t.Fatalf("hosted write received unexpected arguments: %s", frame.Params.Arguments)
				}
				result = `{"content":[{"type":"text","text":"created mock document"}]}`
			case "update_document":
				if string(frame.Params.Arguments) != `{"nodeId":"fixture"}` {
					t.Fatalf("hosted edit received unexpected arguments: %s", frame.Params.Arguments)
				}
				result = `{"content":[{"type":"text","text":"edited mock document"}]}`
			default:
				t.Fatal("unlisted tool reached provider")
			}
		default:
			t.Fatalf("unexpected method: %s", frame.Method)
		}
		return dingTestReply(http.StatusOK, `{"jsonrpc":"2.0","id":`+string(frame.ID)+`,"result":`+result+`}`), nil
	})}}
	tools, err := p.Probe(ctx, docs, credential)
	if err != nil || len(tools) != 3 || tools[0].Name != "get_document_content" || tools[1].Name != "create_document" ||
		tools[2].Name != "update_document" || tools[1].SchemaDigest == "" || !strings.Contains(string(tools[1].InputSchema), `"required":["title"]`) {
		t.Fatalf("bad allowlist result: %v, %v", tools, err)
	}
	raw, err := p.CallTool(ctx, plugin, "get_document_content", json.RawMessage(`{"nodeId":"fixture"}`))
	if err != nil || !strings.Contains(string(raw), "authorized mock document") {
		t.Fatalf("read call failed: %v", err)
	}

	for _, write := range []struct{ tool, input, receipt string }{
		{"create_document", `{"title":"fixture"}`, "created mock document"},
		{"update_document", `{"nodeId":"fixture"}`, "edited mock document"},
	} {
		raw, err := p.CallTool(ctx, plugin, write.tool, json.RawMessage(write.input))
		if err != nil || !strings.Contains(string(raw), write.receipt) {
			t.Fatalf("hosted %s failed: %v", write.tool, err)
		}
	}

	callsBeforeForbidden := calls
	if _, err := p.CallTool(ctx, plugin, "delete_document_block", json.RawMessage(`{}`)); err == nil {
		t.Fatal("unlisted delete should fail")
	}
	if _, err := p.Probe(ctx, docs, "https://mcp-gw.dingtalk.com/server/wiki?key=fixture-secret"); err == nil {
		t.Fatal("wrong product URL should fail")
	}
	if calls != callsBeforeForbidden {
		t.Fatal("blocked calls still reached the provider")
	}
}
