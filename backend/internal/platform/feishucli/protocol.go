// Package feishucli implements the server side of Lark CLI's authsidecar v1.
package feishucli

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

const BackendPrefix = "/api/internal/v1/feishu-cli"
const DocsToolsHeader = "fetch-doc,list-docs,create-doc,update-doc,get-comments,add-comments,fetch-file"

var officeMCPTools = strings.Split(DocsToolsHeader, ",")

const (
	openHost = "open.feishu.cn"
	mcpHost  = "mcp.feishu.cn"
)

// SignedRequest reconstructs the official v1 canonical message from the
// original request URI. Reject URL aliases and encoded path delimiters before
// applying policy; a query can never change the upstream target.
func SignedRequest(r *http.Request, body []byte, secret string, now time.Time) (*url.URL, string, bool) {
	if secret == "" || !strings.HasPrefix(r.URL.EscapedPath(), BackendPrefix+"/") {
		return nil, "", false
	}
	headers := r.Header
	route := strings.TrimPrefix(r.URL.EscapedPath(), BackendPrefix)
	target := headers.Get("X-Lark-Proxy-Target")
	auth := headers.Get("X-Lark-Proxy-Auth-Header")
	scheme, host, ok := strings.Cut(target, "://")
	if !ok || scheme != "https" || strings.ContainsAny(route, "%\\") || !strings.HasPrefix(route, "/") || path.Clean(route) != route {
		return nil, "", false
	}
	if headers.Get("X-Lark-Proxy-Version") != "v1" || headers.Get("X-Lark-Proxy-Identity") != "bot" || !destinationAllowed(host, route, auth, r.Method) {
		return nil, "", false
	}
	timestamp := headers.Get("X-Lark-Proxy-Timestamp")
	sec, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil || time.Unix(sec, 0).Before(now.Add(-60*time.Second)) || time.Unix(sec, 0).After(now.Add(60*time.Second)) {
		return nil, "", false
	}
	out := &url.URL{Scheme: "https", Host: host, Path: route, RawQuery: r.URL.RawQuery, ForceQuery: r.URL.ForceQuery}
	digest := sha256.Sum256(body)
	hexBody := hex.EncodeToString(digest[:])
	canonical := strings.Join([]string{"v1", r.Method, host, out.RequestURI(), hexBody, timestamp, "bot", auth}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	sig, err := hex.DecodeString(headers.Get("X-Lark-Proxy-Signature"))
	if err != nil || headers.Get("X-Lark-Body-SHA256") != hexBody || !hmac.Equal(mac.Sum(nil), sig) {
		return nil, "", false
	}
	return out, auth, true
}

func destinationAllowed(host, route, auth, method string) bool {
	switch host {
	case mcpHost:
		// Lark Docs uses the vendor's MCP internally; this does not expose
		// a model-facing MCP. The outgoing adapter pins its Docs tool set.
		return route == "/mcp" && auth == "X-Lark-MCP-TAT" && method == http.MethodPost
	case openHost:
		if auth != "Authorization" || !strings.HasPrefix(route, "/open-apis/") {
			return false
		}
	default:
		return false
	}
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return false
	}
	pieces := strings.Split(strings.TrimPrefix(route, "/open-apis/"), "/")
	switch pieces[0] {
	case "im":
		return allowsChatRequest(method, route)
	case "message":
		return method == http.MethodPost && route == "/open-apis/message/v4/batch_send"
	case "moments", "bot", "auth", "authen", "application", "tenant", "admin", "security_and_compliance":
		return false
	case "search":
		// The official drive +search shortcut accepts app identity. Limit
		// the exception to cloud documents/Wiki; never relay IM search.
		return route == "/open-apis/search/v2/doc_wiki/search" && method == http.MethodPost
	default:
		return true
	}
}

func allowsChatRequest(method, route string) bool {
	// Message history routes are authorized against the live conversation in
	// the relay, not against CLI arguments. All other supported IM operations
	// retain the provider's own authorization.
	if route == "/open-apis/im/v1/messages" || strings.HasPrefix(route, "/open-apis/im/v1/messages/") {
		return true
	}
	if route == "/open-apis/im/v1/chats" || strings.HasPrefix(route, "/open-apis/im/v1/chats/") {
		return true
	}
	if method == http.MethodGet && strings.HasPrefix(route, "/open-apis/im/v1/files/") && strings.HasSuffix(route, "/folder") {
		return true
	}
	if strings.HasPrefix(route, "/open-apis/im/v1/pins/") || route == "/open-apis/im/v1/pins" || strings.HasPrefix(route, "/open-apis/im/v1/threads/") {
		return true
	}
	return method == http.MethodPost && (route == "/open-apis/im/v2/chats/search" || route == "/open-apis/im/v1/images" || route == "/open-apis/im/v1/files")
}

// RequestBodyLimit leaves room for Feishu's 30 MB file plus multipart overhead.
// Runner applies the same exception to the exact file-upload route.
func RequestBodyLimit(method, route string) int64 {
	if method == http.MethodPost && route == BackendPrefix+"/open-apis/im/v1/files" {
		return 32 << 20
	}
	return 12 << 20
}

// The vendor tool-set header is not the security boundary. The relay must
// validate the RPC itself before adding the tenant token.
func AllowsBody(target *url.URL, body []byte) bool {
	if target.Host != mcpHost {
		return true
	}
	var rpc struct {
		Method string
		Params struct{ Name string }
	}
	if json.Unmarshal(body, &rpc) != nil {
		return false
	}
	switch rpc.Method {
	case "initialize", "notifications/initialized", "ping", "tools/list":
		return true
	case "tools/call":
		return slices.Contains(officeMCPTools, rpc.Params.Name)
	default:
		return false
	}
}
