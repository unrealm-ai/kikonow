package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type stubLandingResolver struct {
	page  service.PublicLandingPage
	found bool
	err   error
	calls []string
}

func (s *stubLandingResolver) ResolvePublic(_ context.Context, suffix string) (service.PublicLandingPage, bool, error) {
	s.calls = append(s.calls, suffix)
	if s.err != nil {
		return service.PublicLandingPage{}, false, s.err
	}
	if !s.found || suffix != s.page.PathSuffix {
		return service.PublicLandingPage{}, false, nil
	}
	return s.page, true, nil
}

func TestWebFilesServesConfiguredLandingPage(t *testing.T) {
	dir := t.TempDir()
	const spaShell = "<!doctype html><title>KIKO SPA</title>"
	const landingHTML = "<!doctype html><title>KIKO Landing</title><h1>Welcome</h1>"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(spaShell), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"robots.txt":    "User-agent: *\nAllow: /\n",
		"sitemap.xml":   "<?xml version=\"1.0\" encoding=\"UTF-8\"?><urlset/>",
		"llms.txt":      "# KIKO\n",
		"llms-full.txt": "# KIKO Full\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	resolver := &stubLandingResolver{
		found: true,
		page: service.PublicLandingPage{
			Version:    3,
			PathSuffix: "landing",
			HTML:       landingHTML,
			UpdatedAt:  time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
		},
	}
	handler := webFilesWithLanding(dir, resolver, nil)

	// GET /landing returns configured HTML with expected headers and ETag.
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/landing", nil))
	if w.Code != http.StatusOK || w.Body.String() != landingHTML {
		t.Fatalf("GET /landing = %d %q", w.Code, w.Body.String())
	}
	if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if nosniff := w.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", nosniff)
	}
	etag := w.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag header")
	}

	// Conditional GET with matching ETag returns 304 Not Modified.
	condReq := httptest.NewRequest(http.MethodGet, "/landing", nil)
	condReq.Header.Set("If-None-Match", etag)
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, condReq)
	if w.Code != http.StatusNotModified || w.Body.Len() != 0 {
		t.Fatalf("conditional GET = %d len=%d", w.Code, w.Body.Len())
	}

	// HEAD /landing returns 200 with empty body.
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/landing", nil))
	if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("HEAD /landing = %d len=%d ct=%q", w.Code, w.Body.Len(), w.Header().Get("Content-Type"))
	}

	// Trailing slash /landing/ redirects to canonical /landing preserving query string.
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/landing/?utm_source=demo", nil))
	if w.Code != http.StatusFound || w.Header().Get("Location") != "/landing?utm_source=demo" {
		t.Fatalf("GET /landing/ = %d Location=%q", w.Code, w.Header().Get("Location"))
	}

	// Unknown non-SPA routes return HTTP 404 instead of a Soft-404 SPA shell.
	for _, unknown := range []string{"/other", "/docs", "/blog", "/invite/"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, unknown, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d %q, want 404", unknown, w.Code, w.Body.String())
		}
	}

	// Static SEO/GEO files are served with HTTP 200 and never query ResolvePublic.
	resolver.calls = nil
	for _, seoPath := range []string{"/robots.txt", "/sitemap.xml", "/llms.txt", "/llms-full.txt"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, seoPath, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", seoPath, w.Code)
		}
		if len(resolver.calls) != 0 {
			t.Fatalf("path %q unexpectedly queried suffix resolver: %v", seoPath, resolver.calls)
		}
	}

	// Invite entries serve the SPA shell uncached with no-referrer and noindex headers.
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/invite/tok", nil))
	if w.Code != http.StatusOK || w.Body.String() != spaShell ||
		w.Header().Get("Cache-Control") != "no-store" ||
		w.Header().Get("Referrer-Policy") != "no-referrer" ||
		!strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("GET /invite/tok = %d headers=%v body=%q", w.Code, w.Header(), w.Body.String())
	}

	// Static assets, auth entries, and reserved SPA routes must never query ResolvePublic.
	resolver.calls = nil
	for _, path := range []string{"/", "/employees", "/employees/", "/robots.txt", "/tasks/secret", "/r/code", "/invite/tok", "/login", "/register", "/assets/missing.js"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if len(resolver.calls) != 0 {
			t.Fatalf("path %q unexpectedly queried suffix resolver: %v", path, resolver.calls)
		}
	}

	// Database lookup failure fails only the requested landing candidate with 503.
	resolver.err = errors.New("database temporarily unavailable")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/landing", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("DB failure status = %d, want 503", w.Code)
	}
}

func TestRootAlwaysServesUnifiedHomepageSPA(t *testing.T) {
	dir := t.TempDir()
	const spaShell = "<!doctype html><title>KIKO SPA</title>"
	const landingHTML = "<!doctype html><title>KIKO Landing</title><h1>Public</h1>"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(spaShell), 0o600); err != nil {
		t.Fatal(err)
	}

	resolver := &stubLandingResolver{
		found: true,
		page: service.PublicLandingPage{
			Version:    2,
			PathSuffix: "landing",
			HTML:       landingHTML,
			UpdatedAt:  time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC),
		},
	}
	handler := webFilesWithLanding(dir, resolver, nil)

	// Root "/" serves the exact same SPA homepage regardless of session cookie state or custom landing page config.
	for _, cookie := range []string{"", "expired-session", "valid-session"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "kiko_session", Value: cookie})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Body.String() != spaShell {
			t.Fatalf("GET / with cookie %q = %d %q, want SPA homepage", cookie, w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Robots-Tag") != "" {
			t.Fatalf("GET / with cookie %q headers = %v", cookie, w.Header())
		}
	}

	// HEAD / returns 200 with empty body.
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/", nil))
	if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("anonymous HEAD / = %d len=%d headers=%v", w.Code, w.Body.Len(), w.Header())
	}

	// /?invitation_token=... serves SPA shell without querying landing page resolver.
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/?invitation_token=invite-secret", nil))
	if w.Code != http.StatusOK || w.Body.String() != spaShell {
		t.Fatalf("invitation GET / = %d %q", w.Code, w.Body.String())
	}

	// /employees and /employees/ always serve the standalone AI Employee Plaza SPA shell (public, no noindex).
	for _, plazaPath := range []string{"/employees", "/employees/"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, plazaPath, nil))
		if w.Code != http.StatusOK || w.Body.String() != spaShell || w.Header().Get("X-Robots-Tag") != "" || w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("GET %s = %d headers=%v %q, want public SPA shell", plazaPath, w.Code, w.Header(), w.Body.String())
		}
	}

	// /login and /register always serve SPA shell with noindex for unauthenticated visitors.
	for _, authPath := range []string{"/login", "/login/", "/register", "/register/"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, authPath, nil))
		if w.Code != http.StatusOK || w.Body.String() != spaShell || !strings.Contains(w.Header().Get("X-Robots-Tag"), "noindex") {
			t.Fatalf("GET %s = %d headers=%v %q, want noindex SPA shell", authPath, w.Code, w.Header(), w.Body.String())
		}
	}
	if len(resolver.calls) != 0 {
		t.Fatalf("root and auth paths unexpectedly queried ResolvePublic: %v", resolver.calls)
	}

	// Explicit suffix /landing remains accessible for both guests and signed-in users.
	for _, cookie := range []string{"", "valid-session"} {
		req := httptest.NewRequest(http.MethodGet, "/landing", nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "kiko_session", Value: cookie})
		}
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Body.String() != landingHTML {
			t.Fatalf("GET /landing with cookie %q = %d %q", cookie, w.Code, w.Body.String())
		}
	}

	// Database lookup failures on landing page lookup do not affect root "/".
	resolver.err = errors.New("db unavailable")
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK || w.Body.String() != spaShell {
		t.Fatalf("GET / with DB error = %d %q, want SPA homepage", w.Code, w.Body.String())
	}
}

func TestLandingPageWorksWithoutStaticWebDir(t *testing.T) {
	resolver := &stubLandingResolver{
		found: true,
		page: service.PublicLandingPage{
			Version:    1,
			PathSuffix: "landing",
			HTML:       "<h1>Standalone</h1>",
		},
	}
	handler := webFilesWithLanding("", resolver, nil)

	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/landing", nil))
	if w.Code != http.StatusOK || w.Body.String() != "<h1>Standalone</h1>" {
		t.Fatalf("GET /landing without web dir = %d %q", w.Code, w.Body.String())
	}

	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/unknown", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("GET /unknown without web dir = %d, want 404", w.Code)
	}
}

func TestWebFilesServesStaticDocsAndBlogPages(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"index.html":                    "<!doctype html><title>KIKO SPA</title>",
		"sitemap.xml":                   `<?xml version="1.0" encoding="UTF-8"?><urlset/>`,
		"docs/index.html":               "<!doctype html><h1>KIKO Docs</h1>",
		"docs/quickstart/index.html":    "<!doctype html><h1>Quickstart</h1>",
		"docs/quickstart.md":            "# Quickstart\n\nBody.\n",
		"blog/index.html":               "<!doctype html><h1>KIKO Blog</h1>",
		"blog/rss.xml":                  `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"/>`,
		"en/docs/index.html":            "<!doctype html><h1>KIKO Docs EN</h1>",
		"en/blog/index.html":            "<!doctype html><h1>KIKO Blog EN</h1>",
		"ko/docs/index.html":            "<!doctype html><h1>KIKO 문서</h1>",
		"ko/docs/quickstart/index.html": "<!doctype html><h1>빠른 시작</h1>",
		"ko/docs/quickstart.md":         "# 빠른 시작\n",
		"ko/blog/index.html":            "<!doctype html><h1>KIKO 블로그</h1>",
		"ko/blog/rss.xml":               `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"/>`,
		"content-assets/site.css":       "body { margin: 0; }",
		"brand/mark.svg":                "<svg/>",
	}
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	resolver := &stubLandingResolver{}
	handler := webFilesWithLanding(dir, resolver, nil)

	// Directory paths without trailing slash and explicit /index.html 301 to canonical trailing-slash URL.
	for _, tc := range []struct {
		req  string
		want string
	}{
		{"/docs", "/docs/"},
		{"/docs?utm_source=zhihu", "/docs/?utm_source=zhihu"},
		{"/docs/index.html", "/docs/"},
		{"/docs/index.html?ref=nav", "/docs/?ref=nav"},
		{"/docs/quickstart", "/docs/quickstart/"},
		{"/docs//quickstart", "/docs/quickstart/"},
		{"/en/docs", "/en/docs/"},
		{"/en/blog", "/en/blog/"},
		{"/ko/docs", "/ko/docs/"},
		{"/ko/docs/quickstart/index.html?ref=language", "/ko/docs/quickstart/?ref=language"},
		{"/ko/blog", "/ko/blog/"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.req, nil))
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != tc.want {
			t.Fatalf("GET %s = %d Location=%q, want 301 %q", tc.req, w.Code, w.Header().Get("Location"), tc.want)
		}
	}

	// Canonical directory index pages serve HTML with 200, no-cache, nosniff, and no noindex tag.
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/docs/", "<!doctype html><h1>KIKO Docs</h1>"},
		{"/docs/quickstart/", "<!doctype html><h1>Quickstart</h1>"},
		{"/blog/", "<!doctype html><h1>KIKO Blog</h1>"},
		{"/en/docs/", "<!doctype html><h1>KIKO Docs EN</h1>"},
		{"/en/blog/", "<!doctype html><h1>KIKO Blog EN</h1>"},
		{"/ko/docs/", "<!doctype html><h1>KIKO 문서</h1>"},
		{"/ko/docs/quickstart/", "<!doctype html><h1>빠른 시작</h1>"},
		{"/ko/blog/", "<!doctype html><h1>KIKO 블로그</h1>"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != http.StatusOK || w.Body.String() != tc.body {
			t.Fatalf("GET %s = %d %q, want 200 %q", tc.path, w.Code, w.Body.String(), tc.body)
		}
		if ct := w.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
			t.Fatalf("GET %s Content-Type = %q", tc.path, ct)
		}
		if cc := w.Header().Get("Cache-Control"); cc != "no-cache" {
			t.Fatalf("GET %s Cache-Control = %q", tc.path, cc)
		}
		if xr := w.Header().Get("X-Robots-Tag"); xr != "" {
			t.Fatalf("GET %s unexpected X-Robots-Tag = %q", tc.path, xr)
		}
	}

	// HEAD on static doc page succeeds with empty body.
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodHead, "/docs/", nil))
	if w.Code != http.StatusOK || w.Body.Len() != 0 {
		t.Fatalf("HEAD /docs/ = %d len=%d", w.Code, w.Body.Len())
	}

	// Markdown mirrors and XML feeds carry explicit UTF-8 media types even without OS mime.types.
	for _, tc := range []struct {
		path   string
		wantCT string
	}{
		{"/docs/quickstart.md", "text/markdown; charset=utf-8"},
		{"/blog/rss.xml", "application/rss+xml; charset=utf-8"},
		{"/ko/docs/quickstart.md", "text/markdown; charset=utf-8"},
		{"/ko/blog/rss.xml", "application/rss+xml; charset=utf-8"},
		{"/sitemap.xml", "application/xml; charset=utf-8"},
	} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != tc.wantCT {
			t.Fatalf("GET %s = %d Content-Type=%q, want 200 %q", tc.path, w.Code, w.Header().Get("Content-Type"), tc.wantCT)
		}
	}

	// Static CSS asset serves cleanly with 200.
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/content-assets/site.css", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "text/css") {
		t.Fatalf("GET /content-assets/site.css = %d ct=%q", w.Code, w.Header().Get("Content-Type"))
	}

	// Missing docs/blog/en routes and directories without index.html return HTTP 404 without hitting DB.
	for _, missing := range []string{"/docs/missing", "/blog/missing/", "/en/", "/en/docs/missing", "/ko/docs/missing", "/brand/", "/brand"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, missing, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", missing, w.Code)
		}
	}

	// None of the reserved content paths should ever query ResolvePublic.
	if len(resolver.calls) != 0 {
		t.Fatalf("static/reserved paths unexpectedly queried ResolvePublic: %v", resolver.calls)
	}
}

func TestWebFilesServesEnglishLandingAndPublicTemplates(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"index.html":                                  "<!doctype html><title>SPA</title>",
		"angel/index.html":                            "<!doctype html><html lang=\"zh-CN\"><h1>KIKO 天使企业 0 号共创计划</h1>",
		"en/index.html":                               "<!doctype html><html lang=\"en\"><h1>KIKO English</h1>",
		"en/angel/index.html":                         "<!doctype html><html lang=\"en\"><h1>KIKO Angel Enterprise Program</h1>",
		"templates/index.html":                        "<!doctype html><h1>AI 员工模板市场</h1>",
		"templates/index.md":                          "# AI 员工模板市场\n",
		"templates/business-analyst/index.html":       "<!doctype html><h1>经营数据分析师</h1>",
		"templates/business-analyst.md":               "# 经营数据分析师\n",
		"en/templates/index.html":                     "<!doctype html><html lang=\"en\"><h1>AI Employee Templates</h1>",
		"en/templates/index.md":                       "# AI Employee Templates\n",
		"en/templates/business-analyst/index.html":    "<!doctype html><html lang=\"en\"><h1>Business Data Analyst</h1>",
		"en/templates/business-analyst.md":            "# Business Data Analyst\n",
		"ko/index.html":                               "<!doctype html><html lang=\"ko-KR\"><h1>KIKO 한국어</h1>",
		"ko/angel/index.html":                         "<!doctype html><html lang=\"ko-KR\"><h1>KIKO 엔젤 프로그램</h1>",
		"ko/templates/index.html":                     "<!doctype html><h1>AI 직원 템플릿</h1>",
		"ko/templates/business-analyst/index.html":    "<!doctype html><h1>비즈니스 데이터 분석가</h1>",
		"ko/templates/business-analyst.md":            "# 비즈니스 데이터 분석가\n",
		"ja/index.html":                               "<!doctype html><html lang=\"ja\"><h1>KIKO 日本語</h1>",
		"ja/angel/index.html":                         "<!doctype html><html lang=\"ja\"><h1>KIKO エンジェル企業プログラム</h1>",
		"ja/templates/index.html":                     "<!doctype html><h1>AI 社員テンプレート</h1>",
		"ja/templates/business-analyst/index.html":    "<!doctype html><h1>経営データアナリスト</h1>",
		"ja/templates/business-analyst.md":            "# 経営データアナリスト\n",
		"zh-tw/index.html":                            "<!doctype html><html lang=\"zh-TW\"><h1>KIKO 繁體中文</h1>",
		"zh-tw/angel/index.html":                      "<!doctype html><html lang=\"zh-TW\"><h1>KIKO 天使企業共創計畫</h1>",
		"zh-tw/templates/index.html":                  "<!doctype html><h1>AI 員工範本</h1>",
		"zh-tw/templates/business-analyst/index.html": "<!doctype html><h1>營運數據分析師</h1>",
		"zh-tw/templates/business-analyst.md":         "# 營運數據分析師\n",
		"ar/index.html":                               "<!doctype html><html lang=\"ar\" dir=\"rtl\"><h1>KIKO العربية</h1>",
		"ar/angel/index.html":                         "<!doctype html><html lang=\"ar\" dir=\"rtl\"><h1>برنامج KIKO للمؤسسات الرائدة</h1>",
		"ar/templates/index.html":                     "<!doctype html><html lang=\"ar\" dir=\"rtl\"><h1>قوالب موظفي الذكاء الاصطناعي</h1>",
		"ar/templates/business-analyst/index.html":    "<!doctype html><html lang=\"ar\" dir=\"rtl\"><h1>محلل بيانات الأعمال</h1>",
		"ar/templates/business-analyst.md":            "# محلل بيانات الأعمال\n",
	}
	for rel, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	resolver := &stubLandingResolver{}
	handler := webFilesWithLanding(dir, resolver, nil)

	for _, tc := range []struct {
		req  string
		want string
	}{
		{"/angel", "/angel/"},
		{"/angel/index.html", "/angel/"},
		{"/en", "/en/"},
		{"/en/index.html", "/en/"},
		{"/en/angel", "/en/angel/"},
		{"/en/angel/index.html", "/en/angel/"},
		{"/templates", "/templates/"},
		{"/templates/business-analyst", "/templates/business-analyst/"},
		{"/en/templates", "/en/templates/"},
		{"/en/templates/business-analyst", "/en/templates/business-analyst/"},
		{"/ko", "/ko/"},
		{"/ko/angel/index.html", "/ko/angel/"},
		{"/ko/templates/business-analyst", "/ko/templates/business-analyst/"},
		{"/ja", "/ja/"},
		{"/ja/angel/index.html", "/ja/angel/"},
		{"/ja/templates/business-analyst", "/ja/templates/business-analyst/"},
		{"/zh-tw", "/zh-tw/"},
		{"/zh-tw/angel/index.html", "/zh-tw/angel/"},
		{"/zh-tw/templates/business-analyst", "/zh-tw/templates/business-analyst/"},
		{"/ar", "/ar/"},
		{"/ar/angel/index.html", "/ar/angel/"},
		{"/ar/templates/business-analyst", "/ar/templates/business-analyst/"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.req, nil))
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != tc.want {
			t.Fatalf("GET %s = %d Location=%q, want 301 %q", tc.req, w.Code, w.Header().Get("Location"), tc.want)
		}
	}

	for _, tc := range []struct {
		path   string
		wantCT string
		substr string
	}{
		{"/angel/", "text/html; charset=utf-8", "KIKO 天使企业 0 号共创计划"},
		{"/en/", "text/html; charset=utf-8", "KIKO English"},
		{"/en/angel/", "text/html; charset=utf-8", "KIKO Angel Enterprise Program"},
		{"/templates/", "text/html; charset=utf-8", "AI 员工模板市场"},
		{"/templates/index.md", "text/markdown; charset=utf-8", "# AI 员工模板市场"},
		{"/templates/business-analyst/", "text/html; charset=utf-8", "经营数据分析师"},
		{"/templates/business-analyst.md", "text/markdown; charset=utf-8", "# 经营数据分析师"},
		{"/en/templates/", "text/html; charset=utf-8", "AI Employee Templates"},
		{"/en/templates/index.md", "text/markdown; charset=utf-8", "# AI Employee Templates"},
		{"/en/templates/business-analyst/", "text/html; charset=utf-8", "Business Data Analyst"},
		{"/en/templates/business-analyst.md", "text/markdown; charset=utf-8", "# Business Data Analyst"},
		{"/ko/", "text/html; charset=utf-8", "KIKO 한국어"},
		{"/ko/angel/", "text/html; charset=utf-8", "KIKO 엔젤 프로그램"},
		{"/ko/templates/", "text/html; charset=utf-8", "AI 직원 템플릿"},
		{"/ko/templates/business-analyst/", "text/html; charset=utf-8", "비즈니스 데이터 분석가"},
		{"/ko/templates/business-analyst.md", "text/markdown; charset=utf-8", "# 비즈니스 데이터 분석가"},
		{"/ja/", "text/html; charset=utf-8", "KIKO 日本語"},
		{"/ja/angel/", "text/html; charset=utf-8", "KIKO エンジェル企業プログラム"},
		{"/ja/templates/", "text/html; charset=utf-8", "AI 社員テンプレート"},
		{"/ja/templates/business-analyst/", "text/html; charset=utf-8", "経営データアナリスト"},
		{"/ja/templates/business-analyst.md", "text/markdown; charset=utf-8", "# 経営データアナリスト"},
		{"/zh-tw/", "text/html; charset=utf-8", "KIKO 繁體中文"},
		{"/zh-tw/angel/", "text/html; charset=utf-8", "KIKO 天使企業共創計畫"},
		{"/zh-tw/templates/", "text/html; charset=utf-8", "AI 員工範本"},
		{"/zh-tw/templates/business-analyst/", "text/html; charset=utf-8", "營運數據分析師"},
		{"/zh-tw/templates/business-analyst.md", "text/markdown; charset=utf-8", "# 營運數據分析師"},
		{"/ar/", "text/html; charset=utf-8", "KIKO العربية"},
		{"/ar/angel/", "text/html; charset=utf-8", "برنامج KIKO للمؤسسات الرائدة"},
		{"/ar/templates/", "text/html; charset=utf-8", "قوالب موظفي الذكاء الاصطناعي"},
		{"/ar/templates/business-analyst/", "text/html; charset=utf-8", "محلل بيانات الأعمال"},
		{"/ar/templates/business-analyst.md", "text/markdown; charset=utf-8", "# محلل بيانات الأعمال"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != http.StatusOK || w.Header().Get("Content-Type") != tc.wantCT || !strings.Contains(w.Body.String(), tc.substr) {
			t.Fatalf("GET %s = %d ct=%q body=%q", tc.path, w.Code, w.Header().Get("Content-Type"), w.Body.String())
		}
	}

	for _, missing := range []string{"/angel/missing/", "/en/angel/missing/", "/templates/missing/", "/en/templates/missing/", "/ko/angel/missing/", "/ko/templates/missing/", "/ja/angel/missing/", "/ja/templates/missing/", "/zh-tw/angel/missing/", "/zh-tw/templates/missing/", "/ar/angel/missing/", "/ar/templates/missing/"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, missing, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", missing, w.Code)
		}
	}
	if len(resolver.calls) != 0 {
		t.Fatalf("reserved /en and /templates paths unexpectedly queried ResolvePublic: %v", resolver.calls)
	}
}

func TestRootServesHomepageSPAWithAboutPageAndSuffixLanding(t *testing.T) {
	dir := t.TempDir()
	const spaShell = "<!doctype html><title>KIKO SPA</title>"
	const aboutLanding = "<!doctype html><html lang=\"zh-CN\"><title>KIKO About</title><h1>About</h1></html>"
	const customLanding = "<!doctype html><title>KIKO Custom Landing</title><h1>Custom</h1>"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(spaShell), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "about"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "about", "index.html"), []byte(aboutLanding), 0o600); err != nil {
		t.Fatal(err)
	}
	// A stale _landing directory from an older build must stay private and never back "/".
	if err := os.MkdirAll(filepath.Join(dir, "_landing"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "_landing", "index.html"), []byte(aboutLanding), 0o600); err != nil {
		t.Fatal(err)
	}

	resolver := &stubLandingResolver{
		found: true,
		page: service.PublicLandingPage{
			Version:    4,
			PathSuffix: "promo",
			HTML:       customLanding,
			UpdatedAt:  time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC),
		},
	}
	handler := webFilesWithLanding(dir, resolver, nil)

	// Guests and members both get the SPA homepage on / without noindex even when a custom landing page is enabled.
	for _, cookie := range []string{"", "expired", "valid-session"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if cookie != "" {
			req.AddCookie(&http.Cookie{Name: "kiko_session", Value: cookie})
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != http.StatusOK || w.Body.String() != spaShell {
			t.Fatalf("GET / with cookie %q = %d %q, want SPA homepage", cookie, w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Robots-Tag") != "" {
			t.Fatalf("GET / with cookie %q headers = %v", cookie, w.Header())
		}
	}

	// The built-in marketing page is a normal public static page at /about/.
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/about/", nil))
	if w.Code != http.StatusOK || w.Body.String() != aboutLanding {
		t.Fatalf("GET /about/ = %d %q", w.Code, w.Body.String())
	}
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/about", nil))
	if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != "/about/" {
		t.Fatalf("GET /about = %d location=%q", w.Code, w.Header().Get("Location"))
	}

	// Custom landing page remains accessible at its configured suffix /promo.
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/promo", nil))
	if w.Code != http.StatusOK || w.Body.String() != customLanding {
		t.Fatalf("GET /promo = %d %q", w.Code, w.Body.String())
	}

	// /?invitation_token=..., /login, and /register still serve the SPA shell.
	w = httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/?invitation_token=tok", nil))
	if w.Code != http.StatusOK || w.Body.String() != spaShell {
		t.Fatalf("invitation GET / = %d %q", w.Code, w.Body.String())
	}
	for _, authPath := range []string{"/login", "/register"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, authPath, nil))
		if w.Code != http.StatusOK || w.Body.String() != spaShell {
			t.Fatalf("GET %s = %d %q, want SPA shell", authPath, w.Code, w.Body.String())
		}
	}

	// Internal _landing storage path is never exposed directly as a public URL.
	resolver.calls = nil
	for _, internalPath := range []string{"/_landing", "/_landing/", "/_landing/index.html"} {
		w = httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, internalPath, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", internalPath, w.Code)
		}
	}
	if len(resolver.calls) != 0 {
		t.Fatalf("internal _landing paths unexpectedly queried ResolvePublic: %v", resolver.calls)
	}

	// Static handler without resolver serves the SPA homepage on /.
	w = httptest.NewRecorder()
	webFiles(dir).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Code != http.StatusOK || w.Body.String() != spaShell {
		t.Fatalf("webFiles GET / = %d %q", w.Code, w.Body.String())
	}
}

func TestLegacyHomePreviewPathsRedirectToRoot(t *testing.T) {
	dir := t.TempDir()
	const spaShell = "<!doctype html><div id=app>spa</div>"
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte(spaShell), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "home-media"), 0o750); err != nil {
		t.Fatalf("mkdir home-media: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "home-media", "manifest.json"), []byte(`{"rows":[]}`), 0o600); err != nil {
		t.Fatalf("write home-media/manifest.json: %v", err)
	}

	resolver := &stubLandingResolver{
		page: service.PublicLandingPage{HTML: "<!doctype html><h1>custom</h1>"},
	}
	handler := webFilesWithLanding(dir, resolver, nil)

	// /new, /new/, /new1, and /new1/ permanently redirect to / preserving query
	// parameters and without querying custom landing pages.
	for _, tc := range []struct {
		path string
		want string
	}{
		{"/new", "/"},
		{"/new/", "/"},
		{"/new?lang=en", "/?lang=en"},
		{"/new1", "/"},
		{"/new1/", "/"},
		{"/new1/?utm_source=demo", "/?utm_source=demo"},
	} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != http.StatusMovedPermanently || w.Header().Get("Location") != tc.want {
			t.Fatalf("GET %s = %d Location=%q, want 301 %q", tc.path, w.Code, w.Header().Get("Location"), tc.want)
		}
		if w.Header().Get("Cache-Control") != "no-cache" {
			t.Fatalf("GET %s Cache-Control = %q, want no-cache", tc.path, w.Header().Get("Cache-Control"))
		}
	}
	if len(resolver.calls) != 0 {
		t.Fatalf("legacy preview paths unexpectedly queried ResolvePublic: %v", resolver.calls)
	}

	// Media wall assets under /home-media/ are served directly and reserved from custom landing pages.
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/home-media/manifest.json", nil))
	if w.Code != http.StatusOK || w.Body.String() != `{"rows":[]}` {
		t.Fatalf("GET /home-media/manifest.json = %d %q", w.Code, w.Body.String())
	}
	for _, reserved := range []string{"about", "new", "new1", "home-media", "legal", "terms", "privacy"} {
		if !service.IsReservedLandingPageSegment(reserved) {
			t.Fatalf("expected %q to be a reserved landing page segment", reserved)
		}
	}

	// Public legal routes serve the SPA shell with cache control and without noindex or landing page DB lookups.
	resolver.calls = nil
	for _, legalPath := range []string{"/terms", "/terms/", "/privacy", "/privacy/", "/legal", "/legal/", "/legal/terms", "/legal/privacy", "/legal/cookie-policy", "/legal/cookie-policy/"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, legalPath, nil))
		if w.Code != http.StatusOK || w.Body.String() != spaShell {
			t.Fatalf("GET %s = %d %q, want SPA shell", legalPath, w.Code, w.Body.String())
		}
		if w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Robots-Tag") != "" {
			t.Fatalf("GET %s headers = %v", legalPath, w.Header())
		}
	}
	for _, badLegalPath := range []string{"/legal/nested/slug", "/legal/BadUpper", "/legal/bad.html"} {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, badLegalPath, nil))
		if w.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want 404", badLegalPath, w.Code)
		}
	}
	if len(resolver.calls) != 0 {
		t.Fatalf("public legal paths unexpectedly queried ResolvePublic: %v", resolver.calls)
	}
}
