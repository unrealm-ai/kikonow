package repository

import (
	"context"
	"encoding/json"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/controller"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type manualCredentialProbe struct{}

func (manualCredentialProbe) Verify(_ context.Context, provider, id, _ string) (service.ChannelCredentialIdentity, error) {
	if provider == "feishu" {
		return service.ChannelCredentialIdentity{TenantID: "tenant-" + id, BotID: "ou_" + id}, nil
	}
	return service.ChannelCredentialIdentity{}, nil
}
func TestManualChannelCredentialsHTTPAndConcurrentSave(t *testing.T) {
	for _, provider := range []string{"feishu", "dingtalk", "wecom"} {
		t.Run(provider, func(t *testing.T) {
			db, _, _, w, actor, agent, cookie := managerFixture(t)
			channels := &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("p", 32)), CredentialProbe: manualCredentialProbe{}}
			api := (&controller.Server{Channels: channels, Auth: &service.AuthService{Store: &AuthStore{DB: db}}, Origin: "http://localhost"}).Handler()
			path := "/api/v1/workspaces/" + w + "/agents/" + agent + "/channels/" + provider
			call := func(method, target string, body any, auth, csrf bool) *httptest.ResponseRecorder {
				raw, e := json.Marshal(body)
				if e != nil {
					t.Fatal(e)
				}
				r := httptest.NewRequest(method, target, strings.NewReader(string(raw)))
				if auth {
					r.Header.Set("Cookie", cookie)
				}
				if csrf {
					r.Header.Set("X-CSRF-Protection", "1")
				}
				out := httptest.NewRecorder()
				api.ServeHTTP(out, r)
				return out
			}
			q := service.ChannelCredentialTest{AppID: "cli_manual", AppSecret: "manual-test-secret"}
			if o := call("POST", path+"/test-connection", q, false, true); o.Code != 401 {
				t.Fatal(o.Code)
			}
			if o := call("POST", path+"/test-connection", q, true, false); o.Code != 403 {
				t.Fatal(o.Code)
			}
			o := call("POST", path+"/test-connection", q, true, true)
			if o.Code != 200 {
				t.Fatal(o.Code, o.Body.String())
			}
			var receipt service.ChannelCredentialReceipt
			if e := json.Unmarshal(o.Body.Bytes(), &receipt); e != nil {
				t.Fatal(e)
			}
			if strings.Contains(o.Body.String(), q.AppSecret) {
				t.Fatal("secret leaked")
			}
			if _, e := channels.GetProvider(context.Background(), w, actor, agent, provider); !service.IsChannelMissing(e) {
				t.Fatal("probe persisted", e)
			}
			body := map[string]any{"version": 0, "app_id": q.AppID, "app_secret": q.AppSecret, "enabled": true}
			if provider != "wecom" {
				if o = call("PUT", path, body, true, true); o.Code != 409 {
					t.Fatal("unguarded save", o.Code)
				}
				body["test_receipt"] = receipt.Receipt
			} else if receipt.CredentialStatus != "format_only" || receipt.Receipt != "" {
				t.Fatal("wecom fake authentication")
			}
			var wg sync.WaitGroup
			results := make(chan int, 2)
			for i := 0; i < 2; i++ {
				wg.Go(func() { results <- call("PUT", path, body, true, true).Code })
			}
			wg.Wait()
			close(results)
			counts := map[int]int{}
			for status := range results {
				counts[status]++
			}
			if counts[200] != 1 || counts[409] != 1 {
				t.Fatal("concurrent save", counts)
			}
			b, e := channels.GetProvider(context.Background(), w, actor, agent, provider)
			if e != nil {
				t.Fatal(e)
			}
			if b.Applied.Status != "pending" || b.IdentityConfirmed != (provider == "feishu") {
				t.Fatal("invented ready", b)
			}
			q.Version = b.Revision
			q.AppID = "cli_replacement"
			o = call("POST", path+"/test-connection", q, true, true)
			if o.Code != 200 {
				t.Fatal(o.Code, o.Body.String())
			}
			if e = json.Unmarshal(o.Body.Bytes(), &receipt); e != nil {
				t.Fatal(e)
			}
			body = map[string]any{"version": q.Version, "app_id": q.AppID, "app_secret": q.AppSecret, "enabled": true, "test_receipt": receipt.Receipt}
			if o = call("PUT", path, body, true, true); o.Code != 409 {
				t.Fatal("unconfirmed rebind", o.Code)
			}
			body["confirmed_impact"] = true
			if o = call("PUT", path, body, true, true); o.Code != 200 {
				t.Fatal("rebind", o.Code, o.Body.String())
			}
			assignDifferentTestCreator(t, db, w, agent)
			if _, e = db.Exec(`UPDATE platform_members SET role='member' WHERE workspace_id=$1 AND user_id=$2`, w, actor); e != nil {
				t.Fatal(e)
			}
			q.Version++
			if o = call("POST", path+"/test-connection", q, true, true); o.Code != 403 {
				t.Fatal("revoked probe", o.Code)
			}
			if o = call("PUT", path, body, true, true); o.Code != 403 {
				t.Fatal("revoked save", o.Code)
			}
		})
	}
}

func TestManualFeishuGroupDiscoveryImmediatelyAfterSave(t *testing.T) {
	db, _, _, w, actor, agent, _ := managerFixture(t)
	ctx := t.Context()
	channels := &service.ChannelService{Store: NewChannelStore(db), Secret: []byte(strings.Repeat("p", 32)), CredentialProbe: manualCredentialProbe{}}
	q := service.ChannelCredentialTest{AppID: "cli_group_test", AppSecret: "synthetic-secret"}
	proof, err := channels.TestCredentials(ctx, w, actor, agent, "feishu", q)
	if err != nil {
		t.Fatal(err)
	}
	b, err := channels.PutManual(ctx, w, actor, agent, "feishu", service.ChannelPut{AppID: q.AppID, AppSecret: &q.AppSecret, Enabled: true, History: service.ChannelHistory{Limit: 20}, Access: service.ChannelAccess{Mode: "all"}}, proof.Receipt, false)
	if err != nil || !b.IdentityConfirmed || b.Applied.Status != "pending" {
		t.Fatal(b, err)
	}
	b, err = channels.GetProvider(ctx, w, actor, agent, "feishu")
	if err != nil || b.TenantID != "tenant-cli_group_test" || b.BotID != "ou_cli_group_test" {
		t.Fatal(b, err)
	}
	calls := 0
	d := &service.ChannelGroupDiscovery{Channels: channels, Store: &ChannelGroupCache{DB: db}, Secret: []byte(strings.Repeat("p", 32)), Provider: feishuGroupListFunc(func(_ context.Context, app, secret, tenant, cursor string) (service.ChannelGroupPage, error) {
		calls++
		if app != q.AppID || tenant != b.TenantID {
			t.Error("wrong identity")
		}
		return service.ChannelGroupPage{Items: []service.ChannelGroupItem{{ID: "oc_fixture", Name: "Fixture"}}}, nil
	})}
	out, err := d.Discover(ctx, w, actor, agent, "")
	if err != nil || calls != 1 || len(out.Items) != 1 || out.Items[0].SelectionToken == "" {
		t.Fatal(out, calls, err)
	}
}
