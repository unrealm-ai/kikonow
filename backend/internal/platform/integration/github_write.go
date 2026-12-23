package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

var githubRepoPart = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)
var errGitHubWriteUnknown = errors.New("GitHub write outcome unknown; check GitHub before retrying")

type githubTarget struct {
	Owner string `json:"owner"`
	Repo  string `json:"repo"`
}

type githubText struct {
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
}

type githubWriteResult struct {
	Number int64  `json:"number"`
	ID     int64  `json:"id,omitempty"`
	URL    string `json:"html_url"`
	Draft  *bool  `json:"draft,omitempty"`
}

type githubWriteRequest struct {
	repository string
	resource   string
	number     int64
	draft      bool
	branch     string
	commit     string
	body       any
}

func (p *MCPProber) callGitHubWrite(ctx context.Context, plugin service.RuntimePlugin, name string, args json.RawMessage) (json.RawMessage, error) {
	auth := plugin.Headers["Authorization"]
	if plugin.Endpoint != "https://api.githubcopilot.com/mcp/readonly" || !strings.HasPrefix(auth, "Bearer ") || len(auth) <= len("Bearer ") ||
		!slices.ContainsFunc(plugin.Tools, func(t service.MCPTool) bool { return t.Name == name }) {
		return githubWriteResponse(nil, "github_write_not_authorized", "This GitHub connection or tool is not authorized.")
	}
	spec, ok := parseGitHubWrite(name, args)
	if !ok {
		return githubWriteResponse(nil, "github_write_invalid_arguments", "Use only the fields defined for this action and provide a valid GitHub target.")
	}
	req, err := newGitHubWriteRequest(ctx, spec, auth)
	if err != nil {
		return nil, err
	}
	client := p.client()
	defer client.CloseIdleConnections()
	res, err := client.Do(req)
	if err != nil {
		return nil, errGitHubWriteUnknown
	}
	defer res.Body.Close() //nolint:errcheck // No more reads after the result has been decoded.
	return finishGitHubWrite(res, spec, name)
}

func parseGitHubWrite(name string, data []byte) (githubWriteRequest, bool) {
	switch name {
	case service.GitHubCreateIssue:
		var in struct {
			githubTarget
			githubText
		}
		if decodeGitHubWrite(data, &in) && in.validTarget() && in.validText() {
			return githubWriteRequest{repository: in.path(), resource: "/issues", body: in.githubText}, true
		}
	case service.GitHubAddComment:
		var in struct {
			githubTarget
			Number int64  `json:"number"`
			Body   string `json:"body"`
		}
		if decodeGitHubWrite(data, &in) && in.validTarget() && in.Number > 0 && in.Number <= 9007199254740991 &&
			validGitHubBody(in.Body) && strings.TrimSpace(in.Body) != "" {
			return githubWriteRequest{repository: in.path(), resource: "/issues/" + strconv.FormatInt(in.Number, 10) + "/comments", number: in.Number, body: map[string]string{"body": in.Body}}, true
		}
	case service.GitHubCreateBranch:
		var in struct {
			githubTarget
			Branch string `json:"branch"`
			Commit string `json:"commit_sha"`
		}
		if decodeGitHubWrite(data, &in) && in.validTarget() && validGitHubBranch(in.Branch) && githubSHA1.MatchString(in.Commit) {
			return githubWriteRequest{repository: in.path(), resource: "/git/refs", branch: in.Branch, commit: in.Commit,
				body: map[string]string{"ref": "refs/heads/" + in.Branch, "sha": in.Commit}}, true
		}
	case service.GitHubCreatePullRequest:
		var in struct {
			githubTarget
			githubText
			Head  string `json:"head"`
			Base  string `json:"base"`
			Draft *bool  `json:"draft"`
		}
		if decodeGitHubWrite(data, &in) && in.validTarget() && in.validText() && validGitHubBranch(in.Head) && validGitHubBranch(in.Base) && in.Head != in.Base {
			draft := in.Draft != nil && *in.Draft
			body := struct {
				githubText
				Head  string `json:"head"`
				Base  string `json:"base"`
				Draft bool   `json:"draft"`
			}{in.githubText, in.Head, in.Base, draft}
			return githubWriteRequest{repository: in.path(), resource: "/pulls", draft: draft, body: body}, true
		}
	}
	return githubWriteRequest{}, false
}

func decodeGitHubWrite(data []byte, dst any) bool {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(dst) == nil && dec.Decode(new(any)) == io.EOF
}

func validGitHubBody(body string) bool {
	return !strings.ContainsRune(body, 0) && utf8.RuneCountInString(body) <= 32000
}

func (t githubTarget) validTarget() bool {
	return githubRepoPart.MatchString(t.Owner) && githubRepoPart.MatchString(t.Repo) &&
		t.Owner != "." && t.Owner != ".." && t.Repo != "." && t.Repo != ".."
}

func (t githubTarget) path() string { return t.Owner + "/" + t.Repo }

func (t githubText) validText() bool {
	return strings.TrimSpace(t.Title) != "" && !strings.ContainsAny(t.Title, "\r\n\x00") &&
		utf8.RuneCountInString(t.Title) <= 256 && validGitHubBody(t.Body)
}

// Apply Git's branch/ref syntax, without requiring a naming prefix. The
// write target is always constructed under refs/heads/, not a caller-supplied
// refspec. GitHub remains authoritative for repository-specific rules.
func validGitHubBranch(ref string) bool {
	if ref == "" || ref == "HEAD" || !utf8.ValidString(ref) || strings.HasPrefix(ref, "-") ||
		strings.HasSuffix(ref, ".") || strings.Contains(ref, "..") || strings.Contains(ref, "@{") ||
		strings.ContainsAny(ref, " ~^:?*[\\") {
		return false
	}
	for _, r := range ref {
		if r < 32 || r == 127 {
			return false
		}
	}
	for _, part := range strings.Split(ref, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}

func newGitHubWriteRequest(ctx context.Context, spec githubWriteRequest, auth string) (*http.Request, error) {
	data, err := json.Marshal(spec.body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.github.com/repos/"+spec.repository+spec.resource, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("Authorization", auth)
	req.Header.Set("User-Agent", "KikoTeam/1.0")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	return req, nil
}

func finishGitHubWrite(res *http.Response, spec githubWriteRequest, name string) (json.RawMessage, error) {
	switch res.StatusCode {
	case http.StatusCreated:
		if name == service.GitHubCreateBranch {
			return readGitHubBranchResult(res, spec)
		}
		return readGitHubWriteResult(res, spec, name)
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return githubWriteResponse(nil, "github_write_denied", "GitHub denied the write, or the target does not exist. Check the connected account's access and repository permissions.")
	case http.StatusUnprocessableEntity, http.StatusBadRequest, http.StatusConflict:
		return githubWriteResponse(nil, "github_write_rejected", "GitHub rejected the request. Check the issue, branch names, commit, and whether the branch or pull request already exists.")
	case http.StatusTooManyRequests:
		return githubWriteResponse(nil, "github_write_rate_limited", "GitHub rate-limited the write. Check the target before retrying.")
	default:
		return nil, errGitHubWriteUnknown
	}
}

func readGitHubBranchResult(res *http.Response, spec githubWriteRequest) (json.RawMessage, error) {
	var result struct {
		Ref    string `json:"ref"`
		Object struct {
			SHA  string `json:"sha"`
			Type string `json:"type"`
		} `json:"object"`
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(data) > 2<<20 || json.Unmarshal(data, &result) != nil ||
		result.Ref != "refs/heads/"+spec.branch || result.Object.SHA != spec.commit || result.Object.Type != "commit" {
		return nil, errGitHubWriteUnknown
	}
	return githubWriteResponse(map[string]string{"branch": spec.branch, "ref": result.Ref, "commit_sha": result.Object.SHA,
		"url": "https://github.com/" + spec.repository + "/tree/" + url.PathEscape(spec.branch)}, "", "")
}

func readGitHubWriteResult(res *http.Response, spec githubWriteRequest, name string) (json.RawMessage, error) {
	var result githubWriteResult
	data, err := io.ReadAll(io.LimitReader(res.Body, (2<<20)+1))
	if err != nil || len(data) > 2<<20 || json.Unmarshal(data, &result) != nil ||
		!validGitHubWriteResult(result, spec, name) {
		return nil, errGitHubWriteUnknown
	}
	if spec.number > 0 {
		result.Number = spec.number
	}
	return githubWriteResponse(result, "", "")
}

func validGitHubWriteResult(r githubWriteResult, spec githubWriteRequest, name string) bool {
	prefix := "https://github.com/" + spec.repository + "/"
	switch name {
	case service.GitHubAddComment:
		if r.ID < 1 {
			return false
		}
		num := strconv.FormatInt(spec.number, 10)
		suffix := num + "#issuecomment-" + strconv.FormatInt(r.ID, 10)
		return strings.EqualFold(r.URL, prefix+"issues/"+suffix) || strings.EqualFold(r.URL, prefix+"pull/"+suffix)
	case service.GitHubCreatePullRequest:
		return r.Number > 0 && r.Draft != nil && *r.Draft == spec.draft && strings.EqualFold(r.URL, prefix+"pull/"+strconv.FormatInt(r.Number, 10))
	case service.GitHubCreateIssue:
		return r.Number > 0 && strings.EqualFold(r.URL, prefix+"issues/"+strconv.FormatInt(r.Number, 10))
	}
	return false
}

func githubWriteResponse(result any, code, message string) (json.RawMessage, error) {
	if code != "" {
		result = map[string]string{"code": code, "message": message}
	}
	body, err := json.Marshal(result)
	if err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"content": []map[string]string{{"type": "text", "text": string(body)}},
		"isError": code != "",
	})
}
