package device

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

const (
	deviceHTTPPair     = "/api/v1/device-pairings"
	deviceHTTPExchange = deviceHTTPPair + "/exchange"
	deviceHTTPAdmin    = "/api/v1/platform/devices"
	deviceHTTPGrant    = "/api/v1/device-grants/"
	deviceHTTPBody     = `{"protocol_version":"v1","name":"Office Mac","capabilities":["read","count-lines","window"],"environment":{"os":"macos","os_version":"15.3","arch":"arm64","client_version":"1.0","cpu_count":8,"memory_bytes":8589934592}}`
)

type deviceHTTPFixture struct {
	t                             *testing.T
	mux                           *http.ServeMux
	hub                           *Hub
	log                           bytes.Buffer
	now                           time.Time
	workspace, base, other, agent string
	sessionExpired                bool
}

func newDeviceHTTPFixture(t *testing.T) *deviceHTTPFixture {
	t.Helper()
	f := &deviceHTTPFixture{t: t, mux: http.NewServeMux(), now: time.Now().UTC().Truncate(time.Second),
		workspace: service.NewID(), other: service.NewID(), agent: service.NewID()}
	f.base = "/api/v1/workspaces/" + f.workspace
	h := New(func(_ context.Context, workspace, owner, agent, hash string) (Access, error) {
		if workspace != f.workspace && workspace != f.other || owner != "alice" && owner != "bob" ||
			agent != "" && agent != f.agent || hash != "" && (hash != platform.HashToken(owner+"-cookie") || f.sessionExpired) {
			return Access{}, fail(403, "agent_forbidden")
		}
		a := Access{DBTime: f.now, WorkspaceName: "Design", OwnerName: owner}
		if agent != "" {
			a.AgentName = "Proofreader"
		}
		if workspace == f.other {
			a.WorkspaceName = "Research"
		}
		return a, nil
	}, slog.New(slog.NewTextHandler(&f.log, nil)))
	h.now = func() time.Time { return f.now }
	f.hub = h
	h.Mount(f.mux, func(r *http.Request) (platform.Account, error) {
		cookie, err := r.Cookie("kiko_session")
		if err != nil {
			return platform.Account{}, platform.Fail("unauthenticated", 401, "missing login")
		}
		if r.Method == http.MethodPost && r.Header.Get("X-CSRF-Protection") != "1" {
			return platform.Account{}, platform.Fail("csrf_rejected", 403, "missing csrf")
		}
		id := strings.TrimSuffix(cookie.Value, "-cookie")
		return platform.Account{ID: id, IsPlatformAdmin: id == "admin"}, nil
	})
	return f
}

// Keys prefixed with Bearer represent a device or pending pairing. All other
// identities use a mock browser session and the normal CSRF header.
func (f *deviceHTTPFixture) request(status int, path, identity, body string, changes ...func(*http.Request)) *httptest.ResponseRecorder {
	f.t.Helper()
	method := http.MethodPost
	if body == "" {
		method = http.MethodGet
	}
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json; charset=utf-8")
	if strings.HasPrefix(identity, "Bearer ") {
		r.Header.Set("Authorization", identity)
	} else if identity != "" {
		r.AddCookie(&http.Cookie{Name: "kiko_session", Value: identity + "-cookie"})
		r.Header.Set("X-CSRF-Protection", "1")
	}
	for _, change := range changes {
		change(r)
	}
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	id := w.Header().Get("X-Request-ID")
	if w.Code != status || !service.ValidID(id) || w.Header().Get("Cache-Control") != "no-store" ||
		w.Header().Get("Content-Type") != "application/json" || status == 204 && w.Body.Len() != 0 {
		f.t.Fatalf("%s %s: HTTP %d, want %d with standard response headers", r.Method, path, w.Code, status)
	}
	if status >= 400 {
		var v struct {
			Error struct {
				Code string
				ID   string `json:"request_id"`
			}
		}
		if json.Unmarshal(w.Body.Bytes(), &v) != nil || v.Error.ID != id || v.Error.Code == "" {
			f.t.Fatal("missing structured device error with matching request ID")
		}
	}
	return w
}

func decodeDeviceHTTP[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (f *deviceHTTPFixture) pair(name, agent string) pairingCodes {
	f.t.Helper()
	body := strings.Replace(deviceHTTPBody, "Office Mac", name, 1)
	if agent != "" {
		body = `{"agent_id":"` + agent + `",` + body[1:]
	}
	v := decodeDeviceHTTP[pairingCodes](f.t, f.request(201, deviceHTTPPair, "", body))
	if v.DeviceCode == "" || v.UserCode == "" || v.UserCode == v.DeviceCode || !v.ExpiresAt.After(f.now) || v.Interval < 1 {
		f.t.Fatal("invalid pairing response")
	}
	return v
}

func (f *deviceHTTPFixture) connect(base, owner, name, agent string, bind bool) exchange {
	f.t.Helper()
	p := f.pair(name, agent)
	body := fmt.Sprintf(`{"user_code":%q,"bind_session":%t}`, p.UserCode, bind)
	g := decodeDeviceHTTP[Grant](f.t, f.request(201, base+"/device-grants", owner, body))
	x := decodeDeviceHTTP[exchange](f.t, f.request(200, deviceHTTPExchange, "Bearer "+p.DeviceCode, "{}"))
	if x.Token == "" || x.GrantID != g.GrantID || x.DeviceID != g.DeviceID || !service.ValidID(g.DeviceID) || !service.ValidID(g.GrantID) {
		f.t.Fatal("exchange did not bind the approved device")
	}
	f.request(204, deviceHTTPGrant+x.GrantID+"/activate", "Bearer "+x.Token, "{}")
	return x
}

func TestDeviceHTTPAuthenticationAndPairing(t *testing.T) {
	f := newDeviceHTTPFixture(t)
	for _, identity := range []string{"alice", "Bearer token"} {
		f.request(401, deviceHTTPPair, identity, deviceHTTPBody)
	}
	f.request(401, deviceHTTPPair, "", deviceHTTPBody, func(r *http.Request) { r.Header.Add("Origin", "https://example.com") })
	f.request(401, deviceHTTPPair, "", deviceHTTPBody, func(r *http.Request) { r.Header["Cookie"] = []string{"", "second=browser"} })
	f.request(401, deviceHTTPAdmin, "", "")
	f.request(403, deviceHTTPAdmin, "alice", "")
	f.request(403, f.base+"/devices", "outsider", "")
	f.request(400, "/api/v1/workspaces/invalid/devices", "alice", "")
	f.request(401, f.base+"/devices", "alice", "", func(r *http.Request) { r.Header.Set("Authorization", "Bearer mixed") })
	f.request(401, f.base+"/devices", "alice", "", func(r *http.Request) {
		*r = *r.WithContext(platform.WithWorkspaceMCP(r.Context(), platform.WorkspaceMCPActor{ID: "alice", Workspace: f.workspace}))
	})
	p := f.pair("Private", f.agent)
	cred, code := "Bearer "+p.DeviceCode, `{"user_code":"`+p.UserCode+`"}`
	f.request(401, deviceHTTPExchange, "alice", "{}")
	f.request(401, deviceHTTPExchange, "Bearer "+p.UserCode, "{}")
	f.request(401, deviceHTTPExchange, cred, "{}", func(r *http.Request) { r.Header.Add("Authorization", cred) })
	f.request(202, deviceHTTPExchange, cred, "{}")
	f.request(403, f.base+"/device-pairings/inspect", "alice", code, func(r *http.Request) { r.Header.Del("X-CSRF-Protection") })
	f.request(403, f.base+"/device-pairings/inspect", "outsider", code)
	preview := f.request(200, f.base+"/device-pairings/inspect", "alice", code).Body.String()
	if !strings.Contains(preview, "Proofreader") || strings.Contains(preview, p.DeviceCode) || strings.Contains(preview, "grant_id") {
		t.Fatal("inspection leaked credentials or issued a grant")
	}
	f.request(202, deviceHTTPExchange, cred, "{}")
	f.request(409, f.base+"/device-grants", "alice", `{"agent_id":"`+service.NewID()+`",`+code[1:])
	first := decodeDeviceHTTP[Grant](t, f.request(201, f.base+"/device-grants", "alice", code))
	retry := decodeDeviceHTTP[Grant](t, f.request(201, f.base+"/device-grants", "alice", code))
	if first.Mode != "single" || first.AgentID != f.agent || first.GrantID != retry.GrantID {
		t.Fatal("device-side employee selection or approval retry changed scope")
	}
	f.request(409, f.base+"/device-grants", "bob", code)
	f.request(401, deviceHTTPGrant+first.GrantID+"/activate", cred, "{}")
	x := decodeDeviceHTTP[exchange](t, f.request(200, deviceHTTPExchange, cred, "{}"))
	f.request(401, deviceHTTPExchange, cred, "{}")
	token := "Bearer " + x.Token
	f.request(401, deviceHTTPGrant+service.NewID()+"/activate", token, "{}")
	f.request(401, deviceHTTPGrant+x.GrantID+"/activate", token, "{}", func(r *http.Request) { r.Header.Set("Cookie", "kiko_session=alice-cookie") })
	f.request(204, deviceHTTPGrant+x.GrantID+"/activate", token, "{}")
	f.request(204, deviceHTTPGrant+x.GrantID+"/activate", token, "{}")
	bad := service.NewID()
	cancel := decodeDeviceHTTP[offer](t, f.request(200, deviceHTTPGrant+x.GrantID+"/poll", token, `{"operation_id":"`+bad+`"}`))
	if cancel.Kind != "cancel" || cancel.ID != bad {
		t.Fatal("renewing an absent operation did not cancel it")
	}
	opPath := deviceHTTPGrant + x.GrantID + "/operations/" + bad
	f.request(409, opPath+"/start", token, "{}")
	f.request(400, opPath+"/complete", token, `{"status":"succeeded","result":[]}`)
	f.request(409, opPath+"/complete", token, `{"status":"succeeded","result":{}}`)
	f.request(204, deviceHTTPGrant+x.GrantID+"/close", token, "{}")
	f.request(204, deviceHTTPGrant+x.GrantID+"/close", token, "{}")
	f.request(410, deviceHTTPGrant+x.GrantID+"/poll", token, "{}")
	for _, value := range []string{p.DeviceCode, p.UserCode, x.Token, "alice-cookie", "Private"} {
		if strings.Contains(f.log.String(), value) {
			t.Fatal("sensitive device data reached diagnostics")
		}
	}
}

func TestDeviceHTTPHeadListCannotApprovePairing(t *testing.T) {
	f := newDeviceHTTPFixture(t)
	p := f.pair("Private", f.agent)
	body := fmt.Sprintf(`{"user_code":%q}`, p.UserCode)
	head := func(r *http.Request) { r.Method = http.MethodHead }
	f.request(200, f.base+"/devices", "alice", body, head)
	f.request(200, deviceHTTPAdmin, "admin", body, head)
	f.request(202, deviceHTTPExchange, "Bearer "+p.DeviceCode, "{}")
	f.request(201, f.base+"/device-grants", "alice", body)
	f.request(200, deviceHTTPExchange, "Bearer "+p.DeviceCode, "{}")
}

func TestDeviceHTTPManagementFiltersPaginationAndRevocation(t *testing.T) {
	f := newDeviceHTTPFixture(t)
	a := f.connect(f.base, "alice", "Studio Mac", f.agent, false)
	f.now = f.now.Add(offlineAfter + time.Second)
	b := f.connect(f.base, "bob", "Office Mac", "", true)
	f.now = f.now.Add(time.Second)
	c := f.connect("/api/v1/workspaces/"+f.other, "alice", "Lab Mac", "", false)
	if a.Mode != "single" || b.Mode != "any" || c.Mode != "any" {
		t.Fatal("unexpected employee mode")
	}
	list := func(path, owner string) page {
		t.Helper()
		response := f.request(200, path, owner, "")
		for _, secret := range []string{a.Token, b.Token, c.Token, "alice-cookie", "bob-cookie", "session_hash", "device_code"} {
			if strings.Contains(response.Body.String(), secret) {
				t.Fatal("device inventory exposed private credentials")
			}
		}
		return decodeDeviceHTTP[page](t, response)
	}
	mine := list(f.base+"/devices", "alice")
	if mine.Total != 1 || len(mine.Items) != 1 || mine.Items[0].DeviceID != a.DeviceID || mine.Counts["total"] != 1 || mine.Counts["offline"] != 1 {
		t.Fatal("workspace inventory must include only the current user's devices in that workspace")
	}
	for index, want := range []exchange{c, b, a} {
		p := list(fmt.Sprintf("%s?page_size=1&page=%d", deviceHTTPAdmin, index+1), "admin")
		if p.Page != index+1 || p.Size != 1 || p.Total != 3 || p.Counts["online"] != 2 || p.Counts["offline"] != 1 || len(p.Items) != 1 ||
			p.Items[0].DeviceID != want.DeviceID || p.Items[0].Environment.Arch != "arm64" || p.Items[0].Environment.MemoryBytes != 8589934592 {
			t.Fatalf("wrong admin inventory on page %d", index+1)
		}
	}
	if p := list(deviceHTTPAdmin+"?page=9", "admin"); p.Items == nil || len(p.Items) != 0 || p.Total != 3 {
		t.Fatal("out-of-range page should return an empty array and original total")
	}
	for filter, expected := range map[string]string{
		"status=offline": a.DeviceID, "q=proofReader": a.DeviceID, "q=BOB": b.DeviceID,
		"q=Research": c.DeviceID, "q=Mac&status=online&page_size=1&page=2": b.DeviceID,
		"q=" + c.DeviceID: c.DeviceID,
	} {
		p := list(deviceHTTPAdmin+"?"+filter, "admin")
		if len(p.Items) != 1 || p.Items[0].DeviceID != expected || p.Counts["total"] != 3 {
			t.Errorf("wrong filtered page for %s", filter)
		}
	}
	revoke := f.base + "/device-grants/" + a.GrantID + "/revoke"
	f.request(404, revoke, "bob", "{}")
	f.request(404, "/api/v1/workspaces/"+f.other+"/device-grants/"+a.GrantID+"/revoke", "alice", "{}")
	f.request(403, deviceHTTPAdmin+"/"+a.DeviceID+"/revoke", "alice", "{}")
	f.request(403, revoke, "alice", "{}", func(r *http.Request) { r.Header.Del("X-CSRF-Protection") })
	f.request(204, revoke, "alice", "{}")
	f.request(204, revoke, "alice", "{}")
	f.request(410, deviceHTTPGrant+a.GrantID+"/poll", "Bearer "+a.Token, "{}")
	f.request(204, deviceHTTPAdmin+"/"+c.DeviceID+"/revoke", "admin", "{}")
	f.request(410, deviceHTTPGrant+c.GrantID+"/activate", "Bearer "+c.Token, "{}")
	f.sessionExpired = true
	f.request(403, deviceHTTPGrant+b.GrantID+"/poll", "Bearer "+b.Token, "{}")
	f.request(410, deviceHTTPGrant+b.GrantID+"/poll", "Bearer "+b.Token, "{}")
	if p := list(deviceHTTPAdmin+"?status=revoked", "admin"); p.Total != 3 || p.Counts["revoked"] != 3 || p.Counts["online"] != 0 {
		t.Fatal("revoked devices still active")
	}
	f.now = f.now.Add(keepHistory + time.Second)
	if p := list(deviceHTTPAdmin, "admin"); p.Total != 0 || p.Counts["total"] != 0 {
		t.Fatal("expired history remained visible")
	}
}

func TestDeviceHTTPOperationDeliveryAndReceipt(t *testing.T) {
	f := newDeviceHTTPFixture(t)
	x := f.connect(f.base, "alice", "Office Mac", "", true)
	y := f.connect(f.base, "bob", "Other Mac", f.agent, false)
	scope := Scope{WorkspaceID: f.workspace, OwnerID: "alice", AgentID: f.agent, GrantID: x.GrantID, TurnID: service.NewID(),
		InputID: service.NewID(), ConversationID: service.NewID(), SessionID: service.NewID(), AssignmentID: service.NewID(),
		Generation: 1, InputCreatedAt: f.now.Add(time.Millisecond)}
	const args = `{"action":"count-lines","path":"private-filename.txt"}`
	const result = `{"exit_code":0,"line_count":372}`
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		out, err := f.hub.Call(ctx, scope, "device_run_action", json.RawMessage(args), "count-key",
			func(ctx context.Context) error { return ctx.Err() })
		if err == nil && string(out) != result {
			err = fmt.Errorf("wrong device result %s", out)
		}
		done <- err
	}()
	base, cred := deviceHTTPGrant+x.GrantID, "Bearer "+x.Token
	poll := func() offer {
		t.Helper()
		return decodeDeviceHTTP[offer](t, f.request(200, base+"/poll", cred, "{}", func(r *http.Request) { *r = *r.WithContext(ctx) }))
	}
	op := poll()
	if op.Kind != "operation" || !service.ValidID(op.ID) || op.Tool != "device_run_action" || string(op.Args) != args || poll().ID != op.ID {
		t.Fatal("delivery or retry changed the authorized operation")
	}
	action := base + "/operations/" + op.ID
	f.request(401, action+"/start", "Bearer "+y.Token, "{}")
	f.request(204, action+"/start", cred, "{}")
	f.request(204, base+"/poll", cred, `{"operation_id":"`+op.ID+`"}`)
	if p := decodeDeviceHTTP[page](t, f.request(200, deviceHTTPAdmin+"?status=busy", "admin", "")); p.Total != 1 || p.Items[0].DeviceID != x.DeviceID {
		t.Fatal("in-flight device missing from busy filter")
	}
	body := `{"status":"succeeded","result":` + result + `}`
	f.request(401, action+"/complete", "Bearer "+y.Token, body)
	f.request(400, action+"/complete", cred, `{"status":"succeeded","result":{"lines":372}}`)
	f.request(400, action+"/complete", cred, `{"status":"failed","error_code":"changed"}`)
	f.request(204, action+"/complete", cred, body)
	f.request(204, action+"/complete", cred, body)
	f.request(409, action+"/complete", cred, `{"status":"failed","error_code":"command_failed"}`)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	admin := f.request(200, deviceHTTPAdmin+"?q=Office", "admin", "")
	p := decodeDeviceHTTP[page](t, admin)
	if p.Total != 1 || p.Items[0].Status != "online" || p.Items[0].OperationCount != 1 || p.Items[0].LastTool != op.Tool || p.Items[0].LastOperationAt.IsZero() {
		t.Fatal("operation outcome was not reflected exactly once in inventory")
	}
	for _, value := range []string{"private-filename.txt", "count-key", "line_count\":372", x.Token, y.Token} {
		if strings.Contains(admin.Body.String(), value) || strings.Contains(f.log.String(), value) {
			t.Fatal("operation contents or credentials reached diagnostics or inventory")
		}
	}
}

func TestDeviceHTTPRejectsMalformedRequestsAndLimits(t *testing.T) {
	f := newDeviceHTTPFixture(t)
	for _, body := range []string{
		" ", "null", "[]", "{", deviceHTTPBody + "{}", deviceHTTPBody + "bad",
		`{"name":"spoof",` + deviceHTTPBody[1:], `{"extra":true,` + deviceHTTPBody[1:],
		strings.Replace(deviceHTTPBody, "Office Mac", "\xff", 1),
		strings.Replace(deviceHTTPBody, "Office Mac", strings.Repeat("x", 256<<10), 1),
		strings.Replace(deviceHTTPBody, `"os":`, `"OS":"linux","os":`, 1),
		strings.Replace(deviceHTTPBody, `"os":`, `"unexpected":true,"os":`, 1),
		strings.Replace(deviceHTTPBody, "macos", "linux", 1),
		strings.Replace(deviceHTTPBody, "count-lines", "read", 1),
		strings.Replace(deviceHTTPBody, "count-lines", "bash", 1),
		strings.Replace(deviceHTTPBody, "v1", "v2", 1),
	} {
		f.request(400, deviceHTTPPair, "", body)
	}
	f.request(400, deviceHTTPPair+"?extra=1", "", deviceHTTPBody)
	for _, typ := range []string{"text/plain", "application/jsonjunk", ""} {
		f.request(400, deviceHTTPPair, "", deviceHTTPBody, func(r *http.Request) { r.Header.Set("Content-Type", typ) })
	}
	f.request(400, deviceHTTPPair, "", deviceHTTPBody, func(r *http.Request) { r.Header.Add("Content-Type", "text/plain") })
	for _, query := range []string{"unknown=value", "page=0", "page=1000001", "page=abc", "page=1&page=2", "page_size=-1", "page_size=101",
		"status=total", "status=unlisted", "q=" + strings.Repeat("界", 101), "q=bad%zz", "q=a;b"} {
		f.request(400, deviceHTTPAdmin+"?"+query, "admin", "")
	}
	f.now = f.now.Add(time.Minute)
	for range 30 {
		f.request(201, deviceHTTPPair, "", deviceHTTPBody)
		f.request(404, f.base+"/device-pairings/inspect", "alice", `{"user_code":"invalid"}`)
	}
	limited := f.request(429, deviceHTTPPair, "", deviceHTTPBody)
	inspect := f.request(429, f.base+"/device-pairings/inspect", "alice", `{"user_code":"invalid"}`)
	if limited.Header().Get("Retry-After") == "" || inspect.Header().Get("Retry-After") == "" {
		t.Fatal("rate-limited response omitted retry interval")
	}
	f.now = f.now.Add(time.Minute)
	f.request(201, deviceHTTPPair, "", deviceHTTPBody)
	f.request(404, f.base+"/device-pairings/inspect", "alice", `{"user_code":"invalid"}`)
}
