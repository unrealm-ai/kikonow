package controller

import (
	"context"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

type githubSetupSigner interface {
	GithubSetupSecret(context.Context, string, string, string, string) (string, error)
}

// The user supplies only the repository and a one-use management token.
// Commit a paused trigger before calling GitHub; on an uncertain external
// result retain that trigger and allow a retry against its same callback.
func (s *Server) saveGithubSubscription(r *http.Request, actor string, st service.TriggerStore, q service.TriggerWrite) (service.Trigger, error) {
	var zero service.Trigger
	setup := *q.GithubSubscription
	q.GithubSubscription = nil
	w, agent, id := workspace(r), r.PathValue("agent_id"), r.PathValue("trigger_id")
	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	var cfg service.TriggerWebhookConfig
	if q.Kind != "webhook" || jsonv2.Unmarshal(q.Config, &cfg) != nil || cfg.Adapter != "github_issue" || q.SigningToken != nil {
		return zero, service.Fail("invalid_github_subscription", 400, "自动订阅仅适用于 GitHub Issue")
	}
	origin, err := url.Parse(s.Origin)
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil || origin.RawQuery != "" || origin.Fragment != "" || (origin.Path != "" && origin.Path != "/") || strings.EqualFold(origin.Hostname(), "localhost") {
		return zero, service.Fail("github_hook_origin_invalid", 400, "自动订阅需要公网 HTTPS 地址")
	}
	signer, ok := st.(githubSetupSigner)
	if !ok {
		return zero, service.Fail("dependency_unavailable", 503, "签名服务不可用")
	}
	// Check the same management capability used by trigger creation before
	// making an outbound request. Existing configuration is not retargeted.
	if id != "" {
		existing, err := st.GetTrigger(ctx, w, actor, agent, id)
		if err != nil {
			return zero, err
		}
		var old service.TriggerWebhookConfig
		if json.Unmarshal(existing.Config, &old) != nil || old.Adapter != "github_issue" {
			return zero, service.Fail("invalid_github_subscription", 400, "不是 GitHub Issue 触发器")
		}
		if existing.Enabled {
			return zero, service.Fail("github_hook_already_enabled", 409, "请先暂停已启用的 GitHub 触发器")
		}
		cfg = old
	} else if _, err := st.ListTriggers(ctx, w, actor, agent); err != nil {
		return zero, err
	}
	client := s.GithubHooks
	if client == nil {
		client = service.NewGithubHookClient()
	}
	repoID, repo, err := client.Resolve(ctx, setup)
	if err != nil {
		return zero, err
	}
	if id != "" && cfg.RepositoryID != repoID {
		return zero, service.Fail("github_hook_repository_mismatch", 409, "不能更改现有订阅的仓库")
	}
	cfg.RepositoryID = repoID
	cfg.Repository = repo
	cfg.HookConfigured = false
	cfg.InstallationID = nil // Repository hook, not GitHub App delivery.
	var marshalErr error
	if q.Config, marshalErr = json.Marshal(cfg); marshalErr != nil {
		return zero, marshalErr
	}
	wantEnabled := q.Enabled
	q.Enabled = false
	saved, err := st.SaveTrigger(ctx, w, actor, agent, id, q)
	if err != nil {
		return zero, err
	}
	s.triggerEndpoint(&saved)
	fail := func(e error) (service.Trigger, error) {
		saved.InitialCredential = nil
		saved.GithubSetupError = "github_hook_unavailable"
		if p, ok := errors.AsType[*service.Error](e); ok {
			saved.GithubSetupError = p.Code
		}
		return saved, nil
	}
	secret, err := signer.GithubSetupSecret(ctx, w, actor, agent, saved.ID)
	if err != nil {
		return fail(err)
	}
	if err = client.Configure(ctx, repo, setup.Token, saved.Endpoint, secret); err != nil {
		return fail(err)
	}
	cfg.HookConfigured = true
	if q.Config, err = json.Marshal(cfg); err != nil {
		return fail(err)
	}
	q.Enabled = wantEnabled
	q.Version = saved.Version
	updated, err := st.SaveTrigger(ctx, w, actor, agent, saved.ID, q)
	if err != nil {
		return fail(err)
	}
	s.triggerEndpoint(&updated)
	return updated, nil
}
