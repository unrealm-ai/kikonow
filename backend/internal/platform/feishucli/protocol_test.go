package feishucli

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestFeishuSidecarV1AllowsOfficeBotAndBlocksMessaging(t *testing.T) {
	const grant = "distinct-fixture-grant"
	now := time.Unix(1760000000, 0)
	for _, tc := range []struct {
		method, dest, route, identity, auth string
		want                                bool
	}{
		{"POST", openHost, "/open-apis/search/v2/doc_wiki/search", "bot", "Authorization", true},
		{"GET", openHost, "/open-apis/search/v2/doc_wiki/search", "bot", "Authorization", false},
		{"POST", openHost, "/open-apis/search/v2/doc_wiki/search", "user", "Authorization", false},
		{"GET", openHost, "/open-apis/bitable/v1/apps/sample?limit=10", "bot", "Authorization", true},
		{"POST", mcpHost, "/mcp", "bot", "X-Lark-MCP-TAT", true},
		{"GET", openHost, "/open-apis/im/v1/messages", "bot", "Authorization", false},
		{"POST", openHost, "/open-apis/im/v1/messages", "bot", "Authorization", false},
		{"POST", openHost, "/open-apis/search/v2/message/search", "bot", "Authorization", false},
		{"GET", openHost, "/open-apis/im/v1/messages/mget", "bot", "Authorization", false},
		{"GET", openHost, "/open-apis/docx/../im/v1/messages", "bot", "Authorization", false},
		{"GET", openHost, "/open-apis/%69m/v1/messages", "bot", "Authorization", false},
		{"GET", "other.invalid", "/open-apis/docx/v1/documents/sample", "bot", "Authorization", false},
		{"GET", openHost, "/open-apis/auth/v3/tenant_access_token/internal", "bot", "Authorization", false},
		{"GET", openHost, "/open-apis/docx/v1/documents/sample", "user", "Authorization", false},
		{"POST", mcpHost, "/mcp", "bot", "X-Lark-MCP-UAT", false},
	} {
		t.Run(tc.identity+" "+tc.method+" "+tc.dest+tc.route, func(t *testing.T) {
			content := []byte("{}")
			r := httptest.NewRequest(tc.method, BackendPrefix+tc.route, nil)
			r.Header.Set("X-Lark-Proxy-Target", "https://"+tc.dest)
			r.Header.Set("X-Lark-Proxy-Auth-Header", tc.auth)
			r.Header.Set("X-Lark-Proxy-Version", "v1")
			r.Header.Set("X-Lark-Proxy-Identity", tc.identity)
			ts := strconv.FormatInt(now.Unix(), 10)
			r.Header.Set("X-Lark-Proxy-Timestamp", ts)
			bodyDigest := sha256.Sum256(content)
			b := hex.EncodeToString(bodyDigest[:])
			r.Header.Set("X-Lark-Body-SHA256", b)
			signature := hmac.New(sha256.New, []byte(grant))
			signature.Write([]byte(strings.Join([]string{"v1", tc.method, tc.dest, tc.route, b, ts, tc.identity, tc.auth}, "\n")))
			r.Header.Set("X-Lark-Proxy-Signature", hex.EncodeToString(signature.Sum(nil)))
			u, auth, ok := SignedRequest(r, content, grant, now)
			if ok != tc.want || ok && (u.String() != "https://"+tc.dest+tc.route || auth != tc.auth) {
				t.Fatalf("request decision=%v: URL %v auth %v", ok, u, auth)
			}
			if _, _, ok := SignedRequest(r, content, "cross-session-grant", now); ok {
				t.Fatal("signature accepted a key from a different session")
			}
			if _, _, ok := SignedRequest(r, content, grant, now.Add(61*time.Second)); ok {
				t.Fatal("expired signature accepted")
			}
		})
	}
}

func TestOfficeMCPOnlyAcceptsAllowedRPC(t *testing.T) {
	target := &url.URL{Host: mcpHost}
	for _, tc := range []struct {
		input   string
		allowed bool
	}{
		{`{"method":"initialize"}`, true},
		{`{"method":"tools/call","params":{"name":"fetch-doc"}}`, true},
		{`{"method":"tools/call","params":{"name":"im_v1_message_list"}}`, false},
		{`{"method":"tools/call","params":{"name":"search-doc"}}`, false},
		{`[{"method":"tools/call","params":{"name":"fetch-doc"}}]`, false},
		{`{"method":"tools/call","params":{"name":"fetch-doc"}} {"method":"tools/call"}`, false},
	} {
		if actual := AllowsBody(target, []byte(tc.input)); actual != tc.allowed {
			t.Fatalf("RPC %s accepted=%t, want %t", tc.input, actual, tc.allowed)
		}
	}
}
