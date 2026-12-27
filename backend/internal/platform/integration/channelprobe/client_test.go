package channelprobe

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	"io"
	"net/http"
	"strings"
	"testing"
)

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestCredentialProbeUsesFixedHTTPAndNeverConnectsWecom(t *testing.T) {
	for _, p := range []string{"feishu", "dingtalk"} {
		t.Run(p, func(t *testing.T) {
			calls := 0
			c := Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method == "GET" && p == "feishu" {
					if r.URL.Scheme != "https" || r.URL.Host != "open.feishu.cn" || r.Header.Get("Authorization") != "Bearer private-token" {
						t.Fatal("unsafe identity lookup")
					}
					var reply string
					switch r.URL.Path {
					case "/open-apis/bot/v3/info":
						reply = `{"code":0,"bot":{"open_id":"ou_bot"}}`
					case "/open-apis/tenant/v2/tenant/query":
						reply = `{"code":0,"data":{"tenant":{"tenant_key":"tenant-key","display_id":"NOT-KEY"}}}`
					default:
						t.Fatal("unexpected identity path")
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
				}
				if r.Method != "POST" || r.URL.Scheme != "https" {
					t.Fatal("unsafe request")
				}
				var body map[string]string
				if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
					t.Fatal(e)
				}
				reply := `{"accessToken":"private-token","expireIn":7200}`
				if p == "feishu" {
					if r.URL.Host != "open.feishu.cn" || body["app_id"] != "id" || body["app_secret"] != "secret" {
						t.Fatal("wrong feishu protocol")
					}
					reply = `{"code":0,"tenant_access_token":"private-token","expire":7200}`
				} else if r.URL.Host != "api.dingtalk.com" || body["appKey"] != "id" || body["appSecret"] != "secret" {
					t.Fatal("wrong ding protocol")
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
			})}
			identity, e := c.Verify(context.Background(), p, "id", "secret")
			if e != nil || (p == "feishu" && (calls != 3 || identity.TenantID != "tenant-key" || identity.BotID != "ou_bot")) || (p == "dingtalk" && (calls != 1 || identity.TenantID != "" || identity.BotID != "")) {
				t.Fatal(identity, e, calls)
			}
		})
	}
	c := Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) { t.Fatal("wecom network call"); return nil, nil })}
	if _, err := c.Verify(context.Background(), "wecom", "bot", "secret"); err == nil {
		t.Fatal("wecom supported")
	}
}
func TestCredentialProbeFailuresAreRedactedAndNeverRedirected(t *testing.T) {
	for _, tc := range []struct {
		status     int
		body, code string
	}{{200, `{"code":1,"msg":"sensitive-secret"}`, "channel_credentials_invalid"}, {200, `{"code":0,"tenant_access_token":"token","expire":0}`, "channel_credentials_invalid"}, {302, ``, "channel_validation_unavailable"}, {429, `{}`, "channel_validation_rate_limited"}, {500, `sensitive-secret`, "channel_validation_unavailable"}, {200, `not-json`, "channel_validation_unavailable"}, {200, strings.Repeat("x", 65537), "channel_validation_unavailable"}} {
		c := Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: tc.status, Body: io.NopCloser(strings.NewReader(tc.body)), Header: http.Header{"Location": []string{"https://evil.invalid"}}}, nil
		})}
		_, e := c.Verify(context.Background(), "feishu", "id", "secret")
		var failure *service.Error
		if !errors.As(e, &failure) || failure.Code != tc.code || strings.Contains(e.Error(), "sensitive") {
			t.Fatal(tc.status, e)
		}
	}
}

func TestFeishuIdentityMissingOrDenied(t *testing.T) {
	for _, tc := range []struct {
		status      int
		reply, code string
	}{{200, `{"code":0,"data":{"tenant":{"display_id":"NOT-KEY"}}}`, "feishu_identity_unconfirmed"}, {200, `{"code":999,"msg":"private-token"}`, "feishu_identity_unconfirmed"}, {403, `{"code":999}`, "feishu_identity_unconfirmed"}, {503, `{}`, "channel_validation_unavailable"}} {
		c := Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
			reply := `{"code":0,"tenant_access_token":"private-token","expire":7200}`
			status := 200
			switch r.URL.Path {
			case "/open-apis/bot/v3/info":
				reply = `{"code":0,"bot":{"open_id":"ou_bot"}}`
			case "/open-apis/tenant/v2/tenant/query":
				reply, status = tc.reply, tc.status
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(reply)), Header: http.Header{}}, nil
		})}
		id, e := c.Verify(context.Background(), "feishu", "cli_id", "secret")
		var failure *service.Error
		if !errors.As(e, &failure) || failure.Code != tc.code || id.TenantID != "" || id.BotID != "" || strings.Contains(e.Error(), "private-token") {
			t.Fatal(id, e)
		}
	}
}

type failingCloseBody struct {
	io.Reader
	closed bool
}

func (b *failingCloseBody) Close() error {
	b.closed = true
	return errors.New("sensitive cleanup error")
}

func TestFeishuIdentityCloseFailureDoesNotChangeVerdict(t *testing.T) {
	for _, status := range []int{200, 429} {
		body := &failingCloseBody{Reader: strings.NewReader(`{"code":0}`)}
		c := Client{Transport: transportFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: body, Header: http.Header{}}, nil
		})}
		raw, err := c.feishuIdentityQuery(context.Background(), "/bot/v3/info", "private-token", "permission denied")
		if !body.closed {
			t.Fatal("response was not closed")
		}
		if status == 200 {
			if err != nil || string(raw) != `{"code":0}` {
				t.Fatal(raw, err)
			}
		} else {
			var failure *service.Error
			if !errors.As(err, &failure) || failure.Code != "channel_validation_rate_limited" {
				t.Fatal(err)
			}
		}
	}
}
