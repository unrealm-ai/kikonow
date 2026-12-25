package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

type TriggerWebhookConfig struct {
	Adapter        string `json:"adapter"`
	Repository     string `json:"repository,omitempty"`
	HookConfigured bool   `json:"hookConfigured,omitempty"`
	RepositoryID   int64  `json:"repositoryId,omitempty"`
	InstallationID *int64 `json:"installationId,omitempty"`
}

type TriggerGithubIssue struct {
	Repository string `json:"repository"`
	Number     int64  `json:"number"`
	Title      string `json:"title"`
}

type githubIssueEvent struct {
	Action     string `json:"action"`
	Repository struct {
		ID       int64  `json:"id"`
		FullName string `json:"full_name"`
	} `json:"repository"`
	Installation *struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Issue struct {
		ID     int64   `json:"id"`
		Number int64   `json:"number"`
		Title  string  `json:"title"`
		Body   *string `json:"body"`
	} `json:"issue"`
}

func (v githubIssueEvent) noticeIssue() *TriggerGithubIssue {
	name, valid := GithubRepositoryName(v.Repository.FullName)
	if !valid || name != v.Repository.FullName || !ValidGithubID(v.Repository.ID) ||
		!ValidGithubID(v.Issue.ID) || !ValidGithubID(v.Issue.Number) {
		return nil
	}
	return &TriggerGithubIssue{Repository: name, Number: v.Issue.Number, Title: v.Issue.Title}
}

func ValidGithubID(n int64) bool { return n > 0 && n <= 9007199254740991 }
func GithubTriggerCommand(raw []byte, event, delivery string, c TriggerWebhookConfig) (TriggerCommand, bool, error) {
	var out TriggerCommand
	bad := func() (TriggerCommand, bool, error) {
		return out, false, Fail("invalid_github_issue", 400, "GitHub事件无效")
	}
	if (event != "issues" && event != "ping") || !ValidID(delivery) || !utf8.Valid(raw) || len(raw) > 256*1024 {
		return bad()
	}
	var v githubIssueEvent
	if err := json.Unmarshal(raw, &v); err != nil {
		return bad()
	}
	if !ValidGithubID(v.Repository.ID) {
		return bad()
	}
	if v.Repository.ID != c.RepositoryID || c.InstallationID != nil && (v.Installation == nil || v.Installation.ID != *c.InstallationID) {
		return out, false, Fail("trigger_source_forbidden", 403, "GitHub来源不匹配")
	}
	// Repository IDs are stable; the full name may change after a rename or
	// transfer. Validate it as metadata before using it in descriptions/URLs.
	name, valid := GithubRepositoryName(v.Repository.FullName)
	if (c.Repository != "" || v.Repository.FullName != "") && (!valid || name != v.Repository.FullName) {
		return bad()
	}
	if event == "ping" {
		return out, true, nil
	}
	if !ValidGithubID(v.Issue.ID) || !ValidGithubID(v.Issue.Number) || len(v.Action) < 1 || len(v.Action) > 32 || strings.TrimSpace(v.Issue.Title) == "" || utf8.RuneCountInString(v.Issue.Title) > 1024 {
		return bad()
	}
	for _, r := range v.Action {
		if r != '_' && (r < 'a' || r > 'z') {
			return bad()
		}
	}
	if v.Issue.Body != nil && utf8.RuneCountInString(*v.Issue.Body) > 64000 {
		return bad()
	}
	if v.Action != "opened" {
		return out, true, nil
	}
	description := fmt.Sprintf("GitHub Issue #%d: %s\n", v.Issue.Number, v.Issue.Title)
	if valid {
		description = fmt.Sprintf("GitHub repository: %s\nIssue: https://github.com/%s/issues/%d\n%s", name, name, v.Issue.Number, description)
	}
	if v.Issue.Body != nil {
		description += *v.Issue.Body
	}
	if utf8.RuneCountInString(description) > 8000 {
		runes := []rune(description)
		description = string(runes[:7990]) + "\n[已截断]"
	}
	key := fmt.Sprintf("[%d,%d]", v.Repository.ID, v.Issue.Number)
	out = TriggerCommand{Version: 1, EventID: fmt.Sprintf("github-issue-opened-%d-%d", v.Repository.ID, v.Issue.ID), Action: "create_task", Description: description, BusinessKey: &key}
	out.GithubIssue = v.noticeIssue()
	return out, false, ValidateTriggerCommand(out)
}
