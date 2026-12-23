package service

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestCLIConfigOnlyAuthentication(t *testing.T) {
	const config = `{"type":"token","fields":[{"key":"token","zh":"示例密钥","en":"Example key","secret":true}]}`
	for _, tc := range []struct {
		name, auth, env, secret string
		want                    map[string]string
	}{
		{"token", config, `{"EXAMPLE_API_KEY":{"from":"token","secret":true}}`, "test-secret", map[string]string{"EXAMPLE_API_KEY": "test-secret"}},
		{"fields", `{"type":"fields","fields":[{"key":"region","zh":"区域","en":"Region","secret":false},{"key":"key","zh":"密钥","en":"Key","secret":true}]}`,
			`{"EXAMPLE_REGION":{"from":"region"},"EXAMPLE_KEY":{"from":"key","secret":true}}`,
			`{"region":"west","key":"test-secret"}`, map[string]string{"EXAMPLE_REGION": "west", "EXAMPLE_KEY": "test-secret"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := CatalogPlugin{Key: "example", Auth: "bearer", Endpoint: "cli://example", ExecutionKind: "cli"}
			if err := json.Unmarshal([]byte(`{"commands":["example"],"version":"1","skills":[],"auth":`+tc.auth+`,"env":`+tc.env+`}`), &p.CLI); err != nil {
				t.Fatal(err)
			}
			if err := p.prepareCLI(nil, map[string]bool{}); err != nil {
				t.Fatal(err)
			}
			if err := (TemplateCatalog{Plugins: []CatalogPlugin{p}}).ValidateCLIProviders(nil); err != nil {
				t.Fatal(err)
			}
			fields, err := p.CLI.Auth.parse(tc.secret)
			if err != nil {
				t.Fatal(err)
			}
			env := map[string]string{}
			if err = p.CLI.inject(env, fields, nil); err != nil || !maps.Equal(env, tc.want) {
				t.Fatal("incorrect mapping", err)
			}
			if _, err = p.CLI.Auth.parse(" "); err == nil {
				t.Fatal("missing credential accepted")
			}
		})
	}
}

func TestCLIRejectsInvalidReleasePolicy(t *testing.T) {
	c, err := BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = c.ValidateCLIProviders(nil); err == nil {
		t.Fatal("missing provider accepted")
	}
	for _, p := range c.Plugins {
		if p.Key != "feishu-cli" {
			continue
		}
		p.CLI.Pins = nil
		for _, tc := range []struct {
			name    string
			binding CLIEnv
		}{
			{"BASH_ENV", CLIEnv{Value: "unsafe"}}, {"PATH", CLIEnv{Value: "unsafe"}}, {"LD_PRELOAD", CLIEnv{Value: "unsafe"}},
			{"EXAMPLE_KEY", CLIEnv{From: "app_secret", Secret: true}},
			{"EXAMPLE_KEY", CLIEnv{From: "missing"}},
			{"EXAMPLE_KEY", CLIEnv{Issued: "access_token"}},
			{"EXAMPLE_KEY", CLIEnv{Value: "foo", From: "app_id"}},
			{"GH_TOKEN", CLIEnv{Value: "conflict"}},
		} {
			p.CLI.Env[tc.name] = tc.binding
			if err = p.prepareCLI(map[string]TemplateResource{"feishu_bot": {Kind: "skill"}}, map[string]bool{"GH_TOKEN": true}); err == nil {
				t.Errorf("invalid mapping accepted for %s", tc.name)
			}
			delete(p.CLI.Env, tc.name)
		}
		return
	}
	t.Fatal("missing fixture")
}

func TestCLITokenCache(t *testing.T) {
	ctx := t.Context()
	var cache cliTokenCache
	var calls atomic.Int32
	key := cliTokenKey{workspace: "workspace", employee: "employee", provider: "provider", pin: RuntimeAccountPin{PluginID: "plugin", ID: "conn", Version: 1}}
	started := make(chan struct{})
	release := make(chan struct{})
	provider := func(context.Context, map[string]string) (CLIIssuance, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return CLIIssuance{Fields: map[string]string{"token": "fixture"}, ExpiresAt: time.Now().Add(time.Hour)}, nil
	}
	fetch := func(k cliTokenKey) {
		v, err := cache.get(ctx, k, provider, nil)
		if err != nil || v["token"] != "fixture" {
			t.Error("missing token", err)
		}
	}
	var group sync.WaitGroup
	for range 12 {
		group.Go(func() { fetch(key) })
	}
	<-started
	close(release)
	group.Wait()
	if calls.Load() != 1 {
		t.Fatal("duplicate exchange")
	}
	for _, change := range []func(*cliTokenKey){
		func(k *cliTokenKey) { k.employee = "other" }, func(k *cliTokenKey) { k.workspace = "other" }, func(k *cliTokenKey) { k.provider = "other" },
		func(k *cliTokenKey) { k.pin.ID = "other" }, func(k *cliTokenKey) { k.pin.SourceRevision++ }, func(k *cliTokenKey) { k.pin.Version++ },
	} {
		other := key
		change(&other)
		before := calls.Load()
		fetch(other)
		if calls.Load() != before+1 {
			t.Fatal("cross-connection cache hit")
		}
	}
	cache.invalidate(key.workspace, key.employee, key.pin.PluginID)
	expired, err := cache.get(ctx, key, func(context.Context, map[string]string) (CLIIssuance, error) {
		return CLIIssuance{Fields: map[string]string{"token": "expired"}, ExpiresAt: time.Now().Add(-time.Minute)}, nil
	}, nil)
	if err == nil || expired != nil {
		t.Fatal("expired exchange accepted")
	}
	before := calls.Load()
	fetch(key)
	if calls.Load() != before+1 {
		t.Fatal("invalidated token reused")
	}
	cache.entries[key].issue.ExpiresAt = time.Now().Add(30 * time.Second)
	fetch(key)
	if calls.Load() != before+2 {
		t.Fatal("near-expiry token reused")
	}
	cache.invalidate(key.workspace, key.employee, key.pin.PluginID)
	for range 2 {
		v, err := cache.get(ctx, key, func(context.Context, map[string]string) (CLIIssuance, error) {
			return CLIIssuance{}, errors.New("offline")
		}, nil)
		if err == nil || v != nil {
			t.Fatal("error returned cached token")
		}
	}
	fetch(key)
	if calls.Load() != before+3 {
		t.Fatal("failed exchange cached")
	}
}
