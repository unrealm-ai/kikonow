package integration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const defaultWechatOAuthAPIBase = "https://api.weixin.qq.com"

// WechatOAuthClient exchanges WeChat Open Platform website authorization codes
// for verified OpenID/UnionID identities and optional profile metadata.
type WechatOAuthClient struct {
	HTTP    *http.Client
	APIBase string
}

type wechatTokenResponse struct {
	ErrCode     int    `json:"errcode"`
	ErrMsg      string `json:"errmsg"`
	AccessToken string `json:"access_token"`
	OpenID      string `json:"openid"`
	UnionID     string `json:"unionid"`
}

type wechatUserInfoResponse struct {
	ErrCode    int    `json:"errcode"`
	ErrMsg     string `json:"errmsg"`
	OpenID     string `json:"openid"`
	UnionID    string `json:"unionid"`
	Nickname   string `json:"nickname"`
	HeadImgURL string `json:"headimgurl"`
}

func (c *WechatOAuthClient) client() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}
	return PublicHTTPClient(nil, 10*time.Second, 15*time.Second)
}

func (c *WechatOAuthClient) apiBase() string {
	if base := strings.TrimRight(strings.TrimSpace(c.APIBase), "/"); base != "" {
		return base
	}
	return defaultWechatOAuthAPIBase
}

func (c *WechatOAuthClient) ExchangeCode(ctx context.Context, appID, appSecret, code string) (service.WechatProfile, error) {
	q := url.Values{}
	q.Set("appid", appID)
	q.Set("secret", appSecret)
	q.Set("code", code)
	q.Set("grant_type", "authorization_code")

	var tok wechatTokenResponse
	if err := c.getJSON(ctx, "/sns/oauth2/access_token", q, &tok); err != nil {
		return service.WechatProfile{}, err
	}
	if tok.ErrCode != 0 {
		return service.WechatProfile{}, mapWechatOAuthError(tok.ErrCode)
	}
	openID := strings.TrimSpace(tok.OpenID)
	accessToken := strings.TrimSpace(tok.AccessToken)
	if openID == "" || accessToken == "" {
		return service.WechatProfile{}, service.Fail("wechat_exchange_failed", 502, "微信登录返回数据不完整，请重新扫码")
	}
	profile := service.WechatProfile{
		OpenID:  openID,
		UnionID: strings.TrimSpace(tok.UnionID),
	}

	// Userinfo enriches display name and avatar; login still proceeds if it transiently fails.
	infoCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	uq := url.Values{}
	uq.Set("access_token", accessToken)
	uq.Set("openid", openID)
	uq.Set("lang", "zh_CN")
	var info wechatUserInfoResponse
	if err := c.getJSON(infoCtx, "/sns/userinfo", uq, &info); err == nil && info.ErrCode == 0 {
		if u := strings.TrimSpace(info.UnionID); u != "" {
			profile.UnionID = u
		}
		profile.Nickname = sanitizeWechatNickname(info.Nickname)
		profile.AvatarURL = sanitizeWechatAvatarURL(info.HeadImgURL)
	}
	return profile, nil
}

func (c *WechatOAuthClient) getJSON(ctx context.Context, path string, query url.Values, dst any) error {
	endpoint := c.apiBase() + path + "?" + query.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return service.Fail("wechat_exchange_failed", 502, "无法构建微信登录校验请求")
	}
	res, err := c.client().Do(req)
	if err != nil {
		return service.Fail("wechat_exchange_failed", 502, "连接微信服务器失败，请稍后重试")
	}
	defer res.Body.Close() //nolint:errcheck // Read-only cleanup.
	if res.StatusCode != http.StatusOK {
		return service.Fail("wechat_exchange_failed", 502, "微信服务器返回异常状态，请稍后重试")
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(dst); err != nil {
		return service.Fail("wechat_exchange_failed", 502, "微信登录响应格式无效，请稍后重试")
	}
	return nil
}

func mapWechatOAuthError(code int) error {
	switch code {
	case 40029, 40163, 42003:
		return service.Fail("wechat_code_invalid", 400, "微信授权码无效或已过期，请刷新二维码重新扫码")
	case 40013, 40125, 40001, 41002, 41004:
		return service.Fail("wechat_app_invalid", 502, "微信开放平台应用凭据无效，请联系管理员核对 AppID 和 AppSecret")
	default:
		return service.Fail("wechat_exchange_failed", 502, "微信登录校验失败，请重新扫码")
	}
}

func sanitizeWechatNickname(raw string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
	}
	clean := strings.TrimSpace(b.String())
	runes := []rune(clean)
	if len(runes) > 100 {
		clean = strings.TrimSpace(string(runes[:100]))
	}
	return clean
}

func sanitizeWechatAvatarURL(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" || len(value) > 2048 {
		return ""
	}
	u, err := url.Parse(value)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "thirdwx.qlogo.cn", "wx.qlogo.cn", "mmbiz.qlogo.cn", "mmbiz.qpic.cn":
	default:
		return ""
	}
	u.Scheme = "https"
	return u.String()
}
