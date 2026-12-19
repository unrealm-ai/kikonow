package channel

import (
	"context"
	"sync"
	"time"

	lark "github.com/larksuite/oapi-sdk-go/v3"
)

const (
	maxCachedClients = 256
	wecomCLITokenTTL = 5 * time.Minute
)

type larkClientKey struct {
	appID      string
	appSecret  string
	noRedirect bool
}

var (
	larkClientsMu sync.Mutex
	larkClients   = map[larkClientKey]*lark.Client{}
)

// cachedLarkClient reuses the official SDK's built-in tenant_access_token cache
// across deliveries, history reads, reactions, group checks and card refreshes.
func cachedLarkClient(appID, appSecret string, noRedirect bool) *lark.Client {
	key := larkClientKey{appID: appID, appSecret: appSecret, noRedirect: noRedirect}
	larkClientsMu.Lock()
	defer larkClientsMu.Unlock()
	if c, ok := larkClients[key]; ok {
		return c
	}
	if len(larkClients) >= maxCachedClients {
		clear(larkClients)
	}
	options := []lark.ClientOptionFunc{lark.WithLogger(quietLogger{}), lark.WithReqTimeout(10 * time.Second)}
	if noRedirect {
		options = append(options, lark.WithHttpClient(noRedirectTaskDetailHTTP()))
	}
	c := lark.NewClient(appID, appSecret, options...)
	larkClients[key] = c
	return c
}

type dingTokenKey struct {
	appID     string
	appSecret string
}

type cachedTokenEntry struct {
	token     string
	expiresAt time.Time
}

var (
	dingTokenMu sync.Mutex
	dingTokens  = map[dingTokenKey]cachedTokenEntry{}
)

func getCachedDingToken(appID, appSecret string, now time.Time) (string, bool) {
	dingTokenMu.Lock()
	defer dingTokenMu.Unlock()
	entry, ok := dingTokens[dingTokenKey{appID: appID, appSecret: appSecret}]
	if !ok || !now.Before(entry.expiresAt) {
		return "", false
	}
	return entry.token, true
}

func putCachedDingToken(appID, appSecret, token string, expireSec int64, now time.Time) {
	ttl := time.Duration(expireSec)*time.Second - 2*time.Minute
	if ttl < time.Minute {
		ttl = time.Minute
	}
	dingTokenMu.Lock()
	defer dingTokenMu.Unlock()
	if len(dingTokens) >= maxCachedClients {
		clear(dingTokens)
	}
	dingTokens[dingTokenKey{appID: appID, appSecret: appSecret}] = cachedTokenEntry{
		token:     token,
		expiresAt: now.Add(ttl),
	}
}

type wecomCLITokenKey struct {
	appID     string
	appSecret string
	resource  string
}

var (
	wecomCLIMu     sync.Mutex
	wecomCLITokens = map[wecomCLITokenKey]cachedTokenEntry{}
)

func getCachedWecomCLIToken(appID, appSecret, resource string, now time.Time) (string, bool) {
	wecomCLIMu.Lock()
	defer wecomCLIMu.Unlock()
	entry, ok := wecomCLITokens[wecomCLITokenKey{appID: appID, appSecret: appSecret, resource: resource}]
	if !ok || !now.Before(entry.expiresAt) {
		return "", false
	}
	return entry.token, true
}

func putCachedWecomCLIToken(appID, appSecret, resource, token string, now time.Time) {
	wecomCLIMu.Lock()
	defer wecomCLIMu.Unlock()
	if len(wecomCLITokens) >= maxCachedClients {
		clear(wecomCLITokens)
	}
	wecomCLITokens[wecomCLITokenKey{appID: appID, appSecret: appSecret, resource: resource}] = cachedTokenEntry{
		token:     token,
		expiresAt: now.Add(wecomCLITokenTTL),
	}
}

func invalidateWecomCLIToken(appID, appSecret, resource string) {
	wecomCLIMu.Lock()
	defer wecomCLIMu.Unlock()
	delete(wecomCLITokens, wecomCLITokenKey{appID: appID, appSecret: appSecret, resource: resource})
}

// Keep context import used cleanly when needed by callers.
var _ = context.Background
