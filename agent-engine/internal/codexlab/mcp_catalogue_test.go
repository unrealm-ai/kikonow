package codexlab

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestMCPBridgeFiltersDiscoveryAndInvocation(t *testing.T) {
	for _, format := range []string{"application/json", "text/event-stream"} {
		t.Run(format, func(t *testing.T) {
			const list = `{"jsonrpc":"2.0","id":1,"result":{"tools":[{"name":"find","inputSchema":{"type":"object"}},{"name":"change"}],"nextCursor":"page-two"}}`
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Authorization") != "Bearer scoped" {
					t.Error("upstream lost Manager grant")
				}
				w.Header().Set("Content-Type", format)
				b, _ := io.ReadAll(r.Body)
				if strings.Contains(string(b), "tools/call") {
					_, _ = io.WriteString(w, "called")
				} else if format == "text/event-stream" {
					_, _ = io.WriteString(w, "event: message\ndata: {\"method\":\"notifications/progress\"}\n\nevent: message\ndata: "+list+"\n\n")
				} else {
					_, _ = io.WriteString(w, list)
				}
			}))
			defer upstream.Close()
			bridge, err := NewMCPBridge("http://127.0.0.1:4188", "", upstream.URL)
			if err != nil {
				t.Fatal(err)
			}
			routes, closeTurn, err := bridge.Register(map[string]MCPServer{"business": {
				URL: upstream.URL + "/mcp", Headers: map[string]string{"Authorization": "Bearer scoped"},
				Tools: []string{"find"},
			}}, false)
			if err != nil {
				t.Fatal(err)
			}
			defer closeTurn()
			route, err := url.Parse(routes["business"].URL)
			if err != nil {
				t.Fatal(err)
			}
			post := func(wire string) *httptest.ResponseRecorder {
				res := httptest.NewRecorder()
				bridge.ServeHTTP(res, httptest.NewRequest(http.MethodPost, route.Path, strings.NewReader(wire)))
				return res
			}
			res := post(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
			if res.Code != 200 || !strings.Contains(res.Body.String(), `"name":"find"`) ||
				strings.Contains(res.Body.String(), `"name":"change"`) || !strings.Contains(res.Body.String(), "page-two") {
				t.Fatalf("unexpected discovery: %d %s", res.Code, res.Body.String())
			}
			if got := post(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"change"}}`).Code; got != 403 {
				t.Fatalf("ungranted tool was callable: %d", got)
			}
			if got := post(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"find"}}`).Code; got != 200 {
				t.Fatalf("granted tool was not callable: %d", got)
			}
			closeTurn()
			if got := post(`{"jsonrpc":"2.0","id":4,"method":"tools/list"}`).Code; got != 404 {
				t.Fatalf("revoked route still exposes metadata: %d", got)
			}
		})
	}
}
