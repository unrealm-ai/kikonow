package controller

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

var cliRevisions = regexp.MustCompile("^[a-z0-9_-]+:[a-f0-9]{64}(,[a-z0-9_-]+:[a-f0-9]{64})*$")

func allowsCLI(c service.HarnessConfig) bool {
	return c.EmployeeResourcesAllowed() && !c.ReportOnly && !c.ConfirmationOnly && !c.CardBoundaryCorrection && c.WorkRole != "assignee" && c.WorkRole != "review"
}

func (s *Server) cliIdentity(r *http.Request) (service.DelegationIdentity, string, string, error) {
	digest, signed, _ := strings.Cut(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
	v, input, err := service.VerifySessionCapability(s.EngineToken+"/cli/"+digest, signed)
	if !cliRevisions.MatchString(digest) || err != nil || input == "" || v.SessionID != r.PathValue("session_id") {
		return v, "", "", service.Fail("unauthenticated", 401, "CLI 运行授权无效")
	}
	return v, input, digest, nil
}
func (s *Server) cliCredential(r *http.Request) string {
	if _, _, _, err := s.cliIdentity(r); err != nil {
		return ""
	}
	return strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
}
func (s *Server) cliEnvironment(r *http.Request) (any, int, error) {
	id, input, digest, err := s.cliIdentity(r)
	if err != nil {
		return nil, 401, err
	}
	store, ok := s.Engines.(service.CapabilityStore)
	if !ok || s.Runtime == nil {
		return nil, 503, service.Fail("dependency_unavailable", 503, "CLI 执行尚未配置")
	}
	cfg, actor, active, err := store.CapabilityContext(r.Context(), id)
	if err != nil {
		return nil, 0, err
	}
	if input != active || !allowsCLI(cfg) {
		return nil, 403, service.Fail("capability_forbidden", 403, "本轮 CLI 授权已失效")
	}
	checkOnly := r.URL.Query().Get("check") == "1"
	if checkOnly {
		if prior := r.Header.Get("X-CLI-Accounts"); prior != "" {
			signed := strings.Split(digest, ",")
			for _, item := range strings.Split(prior, ",") {
				if !slices.Contains(signed, item) {
					return nil, 403, service.Fail("cli_authorization_changed", 403, "CLI 授权已变更")
				}
			}
			digest = prior
		}
	}
	env, err := s.Runtime.CLIEnvironment(cfg.ExecutionContext(r.Context()), cfg.WorkspaceID, actor, cfg.AgentID, cfg.Configuration.Capabilities, digest, checkOnly)
	if s.Logger != nil {
		s.Logger.InfoContext(r.Context(), "CLI authorization checked", "event", "cli.authorization",
			"workspace_id", cfg.WorkspaceID, "agent_id", cfg.AgentID, "actor_id", actor,
			"session_id", id.SessionID, "input_id", input, "generation", id.Generation,
			"account_digest", digest, "check_only", checkOnly, "allowed", err == nil)
	}
	if err != nil {
		return nil, 0, err
	}
	return env, 200, nil
}
