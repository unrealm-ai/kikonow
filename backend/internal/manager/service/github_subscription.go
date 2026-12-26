package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// GithubSubscription is setup-only. Never persist the PAT in trigger config
// or return it to the browser.
type GithubSubscription struct {
	Repository string `json:"repository"`
	Token      string `json:"token"`
}

var githubRepository = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9_.-]{1,100}$`)

func GithubRepositoryName(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "https://github.com/") {
		raw = strings.TrimSuffix(strings.TrimPrefix(raw, "https://github.com/"), "/")
	}
	raw = strings.TrimSuffix(raw, ".git")
	return raw, githubRepository.MatchString(raw) && !strings.HasSuffix(raw, "/.") && !strings.HasSuffix(raw, "/..")
}

// GithubHookClient performs only repository metadata and webhook operations.
// The URL is fixed in production; the client is injectable for HTTP tests.
type GithubHooks interface {
	Resolve(context.Context, GithubSubscription) (int64, string, error)
	Configure(context.Context, string, string, string, string) error
}

type GithubHookClient struct {
	client *http.Client
	base   string
}

func NewGithubHookClient() GithubHookClient {
	return GithubHookClient{base: "https://api.github.com", client: &http.Client{
		Timeout:       12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (g GithubHookClient) request(ctx context.Context, token, method, endpoint string, data any, dest any) error {
	var body io.Reader
	if data != nil {
		raw, err := json.Marshal(data)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.base+endpoint, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("Content-Type", "application/json")
	res, err := g.client.Do(req)
	if err != nil {
		return Fail("github_hook_unavailable", 502, "GitHub 请求结果未知，请检查订阅后重试")
	}
	defer func() { _ = res.Body.Close() }() //nolint:errcheck // Response read failures are handled below.
	if res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 404 {
		return Fail("github_hook_denied", 403, "GitHub 仓库或 Webhook 权限不足")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Fail("github_hook_rejected", 502, "GitHub 拒绝了 Webhook 配置")
	}
	if dest == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, dest) != nil {
		return Fail("github_hook_unavailable", 502, "GitHub 返回无效")
	}
	// Pagination is used only when checking hooks. Avoid treating a partial
	// list as proof that a callback does not already exist.
	if res.Header.Get("Link") != "" && method == http.MethodGet {
		return Fail("github_hook_unavailable", 502, "GitHub Webhook 列表过长，请检查仓库设置")
	}
	return nil
}

func (g GithubHookClient) Resolve(ctx context.Context, setup GithubSubscription) (int64, string, error) {
	repo, ok := GithubRepositoryName(setup.Repository)
	if !ok || len(setup.Token) == 0 || len(setup.Token) > 4096 || strings.ContainsAny(setup.Token, " \r\n\t") {
		return 0, "", Fail("invalid_github_subscription", 400, "请填写 GitHub 仓库和有效凭证")
	}
	var r struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	}
	if err := g.request(ctx, setup.Token, http.MethodGet, "/repos/"+repo, nil, &r); err != nil {
		return 0, "", err
	}
	if !ValidGithubID(r.ID) || !strings.EqualFold(r.FullName, repo) {
		return 0, "", Fail("github_hook_unavailable", 502, "GitHub 仓库身份不匹配")
	}
	return r.ID, r.FullName, nil
}

func (g GithubHookClient) Configure(ctx context.Context, repo, token, endpoint, secret string) error {
	if name, ok := GithubRepositoryName(repo); !ok || name != repo || secret == "" {
		return Fail("invalid_github_subscription", 400, "GitHub订阅配置无效")
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Fail("github_hook_origin_invalid", 400, "自动订阅需要可公网访问的 HTTPS 地址")
	}
	// Reuse a hook whose callback belongs to this exact trigger. Never
	// mutate unrelated hooks or follow response-provided API URLs.
	var hooks []struct {
		ID     int64 `json:"id"`
		Config struct {
			URL string `json:"url"`
		} `json:"config"`
	}
	base := "/repos/" + repo + "/hooks"
	if err := g.request(ctx, token, http.MethodGet, base+"?per_page=100", nil, &hooks); err != nil {
		return err
	}
	body := map[string]any{"active": true, "events": []string{"issues"}, "config": map[string]string{"url": endpoint, "content_type": "json", "secret": secret, "insecure_ssl": "0"}}
	for _, h := range hooks {
		if h.Config.URL == endpoint && ValidGithubID(h.ID) {
			return g.request(ctx, token, http.MethodPatch, base+"/"+strconv.FormatInt(h.ID, 10), body, nil)
		}
	}
	body["name"] = "web"
	return g.request(ctx, token, http.MethodPost, base, body, nil)
}
