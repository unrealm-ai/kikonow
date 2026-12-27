// Package channelprobe performs bounded application credential checks only.
// No WebSocket is opened: in particular a WeCom probe must not evict a live bot.
package channelprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

type Client struct{ Transport http.RoundTripper }

func (c *Client) Verify(ctx context.Context, provider, id, secret string) (service.ChannelCredentialIdentity, error) {
	var identity service.ChannelCredentialIdentity
	// Bound the full probe (not each request) below the browser's 20s timeout.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	token, err := c.authenticate(ctx, provider, id, secret)
	if err != nil || provider != "feishu" {
		return identity, err
	}
	bot, err := c.feishuIdentityQuery(ctx, "/bot/v3/info", token, "无法确认飞书机器人身份，请检查机器人能力是否已启用")
	if err != nil {
		return identity, err
	}
	var botData struct {
		Bot struct {
			OpenID string `json:"open_id"`
		} `json:"bot"`
	}
	if json.Unmarshal(bot, &botData) != nil || !validIdentity(botData.Bot.OpenID) {
		return identity, service.Fail("feishu_identity_unconfirmed", 409, "无法确认飞书机器人身份，请检查机器人能力是否已启用")
	}
	tenant, err := c.feishuIdentityQuery(ctx, "/tenant/v2/tenant/query", token, "无法确认飞书租户身份，请检查应用是否具有 tenant:tenant:readonly 权限及其发布状态")
	if err != nil {
		return identity, err
	}
	var tenantData struct {
		Data struct {
			Tenant struct {
				Key string `json:"tenant_key"`
			} `json:"tenant"`
		} `json:"data"`
	}
	if json.Unmarshal(tenant, &tenantData) != nil || !validIdentity(tenantData.Data.Tenant.Key) {
		return identity, service.Fail("feishu_identity_unconfirmed", 409, "飞书未返回有效租户身份，请检查应用权限后重试")
	}
	return service.ChannelCredentialIdentity{TenantID: tenantData.Data.Tenant.Key, BotID: botData.Bot.OpenID}, nil
}
func validIdentity(v string) bool {
	return v != "" && strings.TrimSpace(v) == v && len(v) <= 200 && !strings.ContainsAny(v, "\r\n\x00")
}
func (c *Client) feishuIdentityQuery(ctx context.Context, path, token, permissionMessage string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://open.feishu.cn/open-apis"+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := http.Client{Transport: c.Transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, service.Fail("channel_validation_unavailable", 503, "飞书身份验证请求未完成，请稍后重试")
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			// Closing a consumed response cannot change the credential verdict.
			// Do not log upstream errors, which may include sensitive data.
			slog.DebugContext(ctx, "Feishu identity response cleanup failed")
		}
	}()
	raw, err := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
	if err != nil || len(raw) > 64<<10 {
		return nil, service.Fail("channel_validation_unavailable", 503, "飞书身份验证响应无效")
	}
	if res.StatusCode == 429 {
		return nil, service.Fail("channel_validation_rate_limited", 429, "渠道验证过于频繁，请稍后重试")
	}
	if res.StatusCode >= 500 || res.StatusCode >= 300 && res.StatusCode < 400 {
		return nil, service.Fail("channel_validation_unavailable", 503, "飞书身份验证服务暂不可用")
	}
	var envelope struct {
		Code *int `json:"code"`
	}
	if res.StatusCode != 200 {
		return nil, service.Fail("feishu_identity_unconfirmed", 409, permissionMessage)
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.Code == nil {
		return nil, service.Fail("channel_validation_unavailable", 503, "飞书身份验证响应无效")
	}
	if *envelope.Code != 0 {
		return nil, service.Fail("feishu_identity_unconfirmed", 409, permissionMessage)
	}
	return raw, nil
}
func (c *Client) authenticate(ctx context.Context, provider, id, secret string) (string, error) {
	endpoint := ""
	var body any
	switch provider {
	case "feishu":
		endpoint = "https://open.feishu.cn/open-apis/auth/v3/tenant_access_token/internal"
		body = map[string]string{"app_id": id, "app_secret": secret}
	case "dingtalk":
		endpoint = "https://api.dingtalk.com/v1.0/oauth2/accessToken"
		body = map[string]string{"appKey": id, "appSecret": secret}
	default:
		return "", service.Fail("channel_validation_unsupported", 400, "此渠道不支持无连接凭据验证")
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	client := http.Client{Transport: c.Transport, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", service.Fail("channel_validation_unavailable", 503, "渠道验证请求未完成，请稍后重试")
	}
	defer func() {
		_ = res.Body.Close() //nolint:errcheck // Closing a consumed HTTP response cannot change the credential verdict.
	}()
	payload, err := io.ReadAll(io.LimitReader(res.Body, (64<<10)+1))
	if err != nil || len(payload) > 64<<10 {
		return "", service.Fail("channel_validation_unavailable", 503, "渠道验证响应无效")
	}
	if res.StatusCode == 429 {
		return "", service.Fail("channel_validation_rate_limited", 429, "渠道验证过于频繁，请稍后重试")
	}
	if res.StatusCode >= 500 || res.StatusCode >= 300 && res.StatusCode < 400 {
		return "", service.Fail("channel_validation_unavailable", 503, "渠道验证服务暂不可用")
	}
	var result map[string]json.RawMessage
	if json.Unmarshal(payload, &result) != nil {
		return "", service.Fail("channel_validation_unavailable", 503, "渠道验证响应无效")
	}
	tokenKey, expiryKey := "accessToken", "expireIn"
	if provider == "feishu" {
		tokenKey = "tenant_access_token"
		expiryKey = "expire"
		var code int
		if json.Unmarshal(result["code"], &code) != nil || code != 0 {
			return "", service.Fail("channel_credentials_invalid", 400, "渠道凭据验证未通过")
		}
	} else if len(result["code"]) > 0 {
		return "", service.Fail("channel_credentials_invalid", 400, "渠道凭据验证未通过")
	}
	var token string
	var expires int64
	if res.StatusCode != 200 || json.Unmarshal(result[tokenKey], &token) != nil || token == "" || json.Unmarshal(result[expiryKey], &expires) != nil || expires <= 0 {
		return "", service.Fail("channel_credentials_invalid", 400, "渠道凭据验证未通过")
	}
	return token, nil
}
