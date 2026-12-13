package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

const (
	dingBusinessEndpoint = "https://api.dingtalk.com"
	dingBusinessHeader   = "X-Kiko-DingTalk-App"
	dingAccessHeader     = "x-acs-dingtalk-access-token"
	dingBodyMax          = 64 << 10
)

var dingResourceID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,256}$`)

type dingBusinessRoute struct {
	plugin  string
	idField string
	method  string
}

var dingBusinessRoutes = map[string]dingBusinessRoute{
	"dingtalk_get_approval_status": {"dingtalk-approvals", "instance_id", http.MethodGet},
	"dingtalk_get_meeting":         {"dingtalk-meetings", "conference_id", http.MethodPost},
}

func (r dingBusinessRoute) path(id string) string {
	if r.method == http.MethodGet {
		q := url.Values{"processInstanceId": {id}}
		return "/v1.0/workflow/processInstances?" + q.Encode()
	}
	// DingTalk uses POST for this read-only conference info query.
	return "/v1.0/conference/videoConferences/" + id
}

func dingBusinessID(raw json.RawMessage, expected string) (string, bool) {
	if len(raw) > 2048 {
		return "", false
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	open, e := d.Token()
	if e != nil || open != json.Delim('{') {
		return "", false
	}
	key, e := d.Token()
	if e != nil || key != expected {
		return "", false
	}
	var id string
	if d.Decode(&id) != nil || !dingResourceID.MatchString(id) {
		return "", false
	}
	closeToken, e := d.Token()
	if e != nil || closeToken != json.Delim('}') {
		return "", false
	}
	if _, e := d.Token(); e != io.EOF {
		return "", false
	}
	return id, true
}

func (p *MCPProber) probeDingTalkBusiness(ctx context.Context, plugin service.Plugin, credential string) error {
	if plugin.Endpoint != dingBusinessEndpoint || plugin.HeaderName != dingBusinessHeader {
		return mcpProtocolError()
	}
	client := p.client()
	defer client.CloseIdleConnections()
	_, err := dingBusinessToken(ctx, client, credential)
	return err
}

func dingBusinessToken(ctx context.Context, client *http.Client, credential string) (string, error) {
	var app struct {
		ID     string `json:"app_id"`
		Secret string `json:"app_secret"`
	}
	if len(credential) > 8192 || json.Unmarshal([]byte(credential), &app) != nil ||
		!dingResourceID.MatchString(app.ID) || strings.TrimSpace(app.Secret) == "" || len(app.Secret) > 4096 {
		return "", service.Fail("invalid_plugin_credential", 422, "需要钉钉企业内部应用的 AppKey 和 AppSecret")
	}
	wire, err := json.Marshal(map[string]string{"appKey": app.ID, "appSecret": app.Secret})
	if err != nil {
		return "", mcpProtocolError()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, dingBusinessEndpoint+"/v1.0/oauth2/accessToken", bytes.NewReader(wire))
	if err != nil {
		return "", mcpProtocolError()
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return "", service.Fail("mcp_unavailable", 502, "钉钉令牌服务暂不可达")
	}
	defer res.Body.Close() //nolint:errcheck // The response is read below.
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return "", service.Fail("mcp_unavailable", 502, "钉钉令牌服务暂不可用")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, dingBodyMax+1))
	if err != nil {
		return "", service.Fail("mcp_unavailable", 502, "未收到完整的钉钉认证回执")
	}
	var result struct {
		Token  string          `json:"accessToken"`
		Expiry int64           `json:"expireIn"`
		Code   json.RawMessage `json:"code"`
	}
	if res.StatusCode != http.StatusOK || len(data) > dingBodyMax || json.Unmarshal(data, &result) != nil ||
		len(result.Code) != 0 || !dingValidToken(result.Token) || result.Expiry <= 0 || result.Expiry > 86400 {
		return "", service.Fail("mcp_auth_failed", 422, "钉钉应用认证失败，请检查应用凭证或发布状态")
	}
	return result.Token, nil
}

func dingValidToken(token string) bool {
	if token == "" || len(token) > 16384 {
		return false
	}
	for _, c := range token {
		if c < '!' || c > '~' {
			return false
		}
	}
	return true
}

func (p *MCPProber) callDingTalkBusiness(ctx context.Context, plugin service.RuntimePlugin, name string, args json.RawMessage) (json.RawMessage, error) {
	route, ok := dingBusinessRoutes[name]
	if !ok || plugin.PluginID != service.CatalogID("plugin", route.plugin) || plugin.Endpoint != dingBusinessEndpoint {
		return nil, mcpProtocolError()
	}
	id, ok := dingBusinessID(args, route.idField)
	if !ok {
		return dingBusinessContent(true, "钉钉工具参数无效，请提供指定资源的 ID 而不是 URL 或用户身份。")
	}

	client := p.client()
	defer client.CloseIdleConnections()
	token, err := dingBusinessToken(ctx, client, plugin.Headers[dingBusinessHeader])
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, route.method, dingBusinessEndpoint+route.path(id), nil)
	if err != nil {
		return nil, mcpProtocolError()
	}
	req.Header.Set(dingAccessHeader, token)
	req.Header.Set("Accept", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return nil, service.Fail("mcp_unavailable", 502, "钉钉服务暂不可达")
	}
	defer res.Body.Close() //nolint:errcheck // The response is read below.
	if res.StatusCode != http.StatusOK {
		return dingBusinessHTTPError(res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, dingBodyMax+1))
	if err != nil {
		return nil, service.Fail("mcp_unavailable", 502, "未收到完整的钉钉回执")
	}
	if len(raw) > dingBodyMax {
		return dingBusinessContent(true, "钉钉回执超过读取上限。")
	}
	return dingBusinessResponse(name, id, raw)
}

func dingBusinessHTTPError(status int) (json.RawMessage, error) {
	switch status {
	case http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		// Several API errors are HTTP 400, including insufficient workflow
		// scope. Do not reflect raw upstream messages or resource existence.
		return dingBusinessContent(true, "钉钉未返回该资源：请核对资源 ID 和当前应用的权限及可见范围。")
	case http.StatusTooManyRequests:
		return dingBusinessContent(true, "钉钉调用频率受限，请稍后重试。")
	default:
		return dingBusinessContent(true, "钉钉服务暂时未能完成查询。")
	}
}

func dingBusinessResponse(name, id string, raw []byte) (json.RawMessage, error) {
	var result any
	switch name {
	case "dingtalk_get_approval_status":
		// Do not forward form data, participants, title, or operation records.
		var data struct {
			Code   json.RawMessage `json:"code"`
			Result *struct {
				Status     string `json:"status"`
				Result     string `json:"result,omitempty"`
				CreateTime string `json:"createTime,omitempty"`
				FinishTime string `json:"finishTime,omitempty"`
			} `json:"result"`
		}
		if json.Unmarshal(raw, &data) != nil || len(data.Code) != 0 || data.Result == nil || data.Result.Status == "" {
			return dingBusinessContent(true, "未收到有效的钉钉审批状态，请核对资源 ID 和应用权限。")
		}
		result = data.Result
	case "dingtalk_get_meeting":
		// Joining links often embed credentials. Do not return links,
		// creators or participants, meeting access codes, or recordings.
		var data struct {
			Code     json.RawMessage `json:"code"`
			ConfInfo *struct {
				ID       string `json:"conferenceId"`
				Title    string `json:"title,omitempty"`
				Status   *int64 `json:"status,omitempty"`
				Duration *int64 `json:"confDuration,omitempty"`
				Start    *int64 `json:"startTime,omitempty"`
				End      *int64 `json:"endTime,omitempty"`
			} `json:"confInfo"`
		}
		if json.Unmarshal(raw, &data) != nil || len(data.Code) != 0 || data.ConfInfo == nil || data.ConfInfo.ID != id {
			return dingBusinessContent(true, "未收到有效的钉钉会议信息，请核对会议 ID 和应用权限。")
		}
		result = data.ConfInfo
	default:
		return nil, mcpProtocolError()
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return nil, mcpProtocolError()
	}
	if len(encoded) > 8192 {
		return dingBusinessContent(true, "钉钉回执超过工具输出上限。")
	}
	return dingBusinessContent(false, string(encoded))
}

func dingBusinessContent(failed bool, body string) (json.RawMessage, error) {
	return json.Marshal(map[string]any{
		"isError": failed,
		"content": []map[string]string{{"type": "text", "text": body}},
	})
}

const dingPersonalCatalogEndpoint = "https://mcp-gw.dingtalk.com/mserver"
const dingTodoProduct = "0f51140eddcd913106c5821a4d0cd577b2d1a0b6cb452dd0e51ab41facf3a83c"

// Public official product IDs, not credential-bearing URLs. Pinned from
// DingTalk Workspace CLI v1.0.72, internal/syncdata/endpoints.go.
var dingPersonalMCPServices = map[string]string{
	"dingtalk":          dingTodoProduct,
	"dingtalk-docs":     "91e17caf44f6ca1ed9c6ce614221a518ac93300ece63ca8d7e9b133f912e0607",
	"dingtalk-sheets":   "f7340bef5170f3baf97815989fc2bff68f4c293be82b2106c5d3e9cbbb14a17f",
	"dingtalk-aitable":  "5f0d121611f14e878f7d42c3e32bf6c4a790d433066adae38c062a657c397047",
	"dingtalk-calendar": "3cb83d4ac411227c44c1abde4e4bfbae0ea2c172b83a78a33ffc3821d0d1be47",
	"dingtalk-wiki":     "wiki",
	"dingtalk-minutes":  "1e798e16a79e82eb7933050fbd58ed3ba8934170efb7c92565e39a1fb1c888e1",
}

// dingPersonalMCPDestination selects the remote service by the official
// catalogue ID, not the model or a client-supplied host/path. The personal key
// is sent only as part of the verified DingTalk URL. For recognized plugins,
// the bool remains true for malformed input so callers cannot fall back to an
// unvalidated generic MCP transport.
func dingPersonalMCPDestination(pluginID, endpoint, credential string) (string, bool, error) {
	for key, product := range dingPersonalMCPServices {
		if pluginID != service.CatalogID("plugin", key) {
			continue
		}
		if endpoint != dingPersonalCatalogEndpoint {
			return "", true, mcpProtocolError()
		}
		return dingPersonalURL(product, credential)
	}
	return "", false, nil
}

func dingPersonalURL(product, credential string) (string, bool, error) {
	invalid := func() (string, bool, error) {
		return "", true, service.Fail("invalid_plugin_credential", 422, "请从钉钉 MCP 市场复制该产品的完整 Streamable HTTP 地址（包含 key）")
	}
	credential = strings.TrimSpace(credential)
	if len(credential) == 0 || len(credential) > 8192 || strings.Contains(credential, "#") {
		return invalid()
	}
	u, err := url.Parse(credential)
	if err != nil || u.Scheme != "https" || u.Host != "mcp-gw.dingtalk.com" || u.User != nil || u.Opaque != "" || u.RawPath != "" {
		return invalid()
	}
	legacyTodo := product == dingTodoProduct && (u.Path == "/server/todo" || u.Path == "/mserver/todo")
	if !legacyTodo && u.Path != "/server/"+product && u.Path != "/mserver/"+product {
		return invalid()
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(query) != 1 || len(query["key"]) != 1 || !dingValidToken(query.Get("key")) {
		return invalid()
	}
	return u.String(), true, nil
}
