package integration

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func writeTestJSON(t *testing.T, w http.ResponseWriter, body any) {
	t.Helper()
	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Errorf("encode test response failed: %v", err)
	}
}

func TestWechatOAuthClientExchangeCode(t *testing.T) {
	t.Run("happy path with profile enrichment and sanitization", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/sns/oauth2/access_token":
				if r.URL.Query().Get("appid") != "wx1234567890abcdef" || r.URL.Query().Get("secret") != "secret-value" || r.URL.Query().Get("code") != "code-1" {
					t.Errorf("unexpected token query: %s", r.URL.RawQuery)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				writeTestJSON(t, w, map[string]any{
					"access_token": "wx-tok-1",
					"openid":       "openid-1",
					"unionid":      "unionid-1",
				})
			case "/sns/userinfo":
				writeTestJSON(t, w, map[string]any{
					"openid":     "openid-1",
					"unionid":    "unionid-1",
					"nickname":   "  张\n三\t" + strings.Repeat("a", 120),
					"headimgurl": "http://thirdwx.qlogo.cn/mmopen/avatar.png",
				})
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()

		c := &WechatOAuthClient{HTTP: srv.Client(), APIBase: srv.URL}
		p, err := c.ExchangeCode(context.Background(), "wx1234567890abcdef", "secret-value", "code-1")
		if err != nil {
			t.Fatalf("ExchangeCode failed: %v", err)
		}
		if p.OpenID != "openid-1" || p.UnionID != "unionid-1" {
			t.Fatalf("unexpected identity: %+v", p)
		}
		if strings.ContainsAny(p.Nickname, "\n\t") || len([]rune(p.Nickname)) != 100 {
			t.Fatalf("unexpected sanitized nickname: len=%d %q", len([]rune(p.Nickname)), p.Nickname)
		}
		if p.AvatarURL != "https://thirdwx.qlogo.cn/mmopen/avatar.png" {
			t.Fatalf("expected https upgraded WeChat avatar, got %q", p.AvatarURL)
		}
	})

	t.Run("drops non-wechat avatar host and survives userinfo failure", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/sns/oauth2/access_token":
				writeTestJSON(t, w, map[string]any{
					"access_token": "wx-tok-2",
					"openid":       "openid-2",
				})
			case "/sns/userinfo":
				writeTestJSON(t, w, map[string]any{
					"openid":     "openid-2",
					"unionid":    "unionid-2",
					"nickname":   "Alice",
					"headimgurl": "https://evil.example/tracker.png",
				})
			}
		}))
		defer srv.Close()

		c := &WechatOAuthClient{HTTP: srv.Client(), APIBase: srv.URL}
		p, err := c.ExchangeCode(context.Background(), "wx1234567890abcdef", "secret", "code-2")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if p.AvatarURL != "" || p.UnionID != "unionid-2" || p.Nickname != "Alice" {
			t.Fatalf("unexpected profile: %+v", p)
		}

		srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/sns/oauth2/access_token" {
				writeTestJSON(t, w, map[string]any{"access_token": "tok", "openid": "openid-3", "unionid": "unionid-3"})
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer srv2.Close()
		c2 := &WechatOAuthClient{HTTP: srv2.Client(), APIBase: srv2.URL}
		p2, err := c2.ExchangeCode(context.Background(), "wx1234567890abcdef", "secret", "code-3")
		if err != nil || p2.OpenID != "openid-3" || p2.Nickname != "" {
			t.Fatalf("userinfo failure should degrade gracefully: %+v err=%v", p2, err)
		}
	})

	t.Run("maps WeChat error codes without leaking secrets", func(t *testing.T) {
		for _, tc := range []struct {
			errCode  int
			wantCode string
			wantHTTP int
		}{
			{40029, "wechat_code_invalid", 400},
			{40163, "wechat_code_invalid", 400},
			{40013, "wechat_app_invalid", 502},
			{40125, "wechat_app_invalid", 502},
			{99999, "wechat_exchange_failed", 502},
		} {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				writeTestJSON(t, w, map[string]any{"errcode": tc.errCode, "errmsg": "secret-should-not-leak"})
			}))
			c := &WechatOAuthClient{HTTP: srv.Client(), APIBase: srv.URL}
			_, err := c.ExchangeCode(context.Background(), "wx1", "top-secret-app-key", "code")
			srv.Close()
			if se, ok := errors.AsType[*service.Error](err); !ok || se.Code != tc.wantCode || se.Status != tc.wantHTTP || strings.Contains(se.Message, "top-secret") {
				t.Fatalf("errcode=%d got err=%v want code=%s status=%d", tc.errCode, err, tc.wantCode, tc.wantHTTP)
			}
		}
	})
}
