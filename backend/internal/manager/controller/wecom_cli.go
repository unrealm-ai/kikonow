package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/integration"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func wecomCLIPin(cfg service.HarnessConfig) (platform.RuntimeAccountPin, bool) {
	if !cfg.EmployeeResourcesAllowed() || cfg.ReportOnly || cfg.ConfirmationOnly || cfg.CardBoundaryCorrection ||
		cfg.Mode == "task" && cfg.WorkRole != "ordinary" || cfg.Configuration.Capabilities == nil {
		return platform.RuntimeAccountPin{}, false
	}
	for _, pin := range cfg.Configuration.Capabilities.Accounts {
		if adapter, ok := platform.BusinessAdapter(pin.PluginID); ok && adapter.Provider == "wecom" &&
			pin.Source == platform.ChannelPluginSource && pin.ChannelDefault && pin.ChannelBindingID != "" {
			return pin, true
		}
	}
	return platform.RuntimeAccountPin{}, false
}

func (s *Server) prepareWecomCLI(v *service.HarnessConfig, id service.DelegationIdentity, supported bool) {
	if !supported || len(s.EngineToken) < 32 || s.Runtime == nil || s.Runtime.Channels == nil {
		return
	}
	pin, ok := wecomCLIPin(*v)
	if !ok {
		return
	}
	id.InputID = v.InputID
	// Reuse the existing signed execution identity with a provider-specific
	// signing key. Record the binding generation so the grant cannot follow a rebind.
	binding := platform.FeishuCLIBinding{ID: pin.ChannelBindingID, Generation: pin.Version, Epoch: pin.SourceRevision}
	v.WecomCLIGrant = encodeFeishuGrant(s.EngineToken+":wecom-cli", feishuCLIGrant{id, binding, time.Now().Add(65 * time.Minute).Unix()})
}

func (s *Server) wecomCLICredential(ctx context.Context, grant feishuCLIGrant) (string, bool) {
	id := grant.Identity
	cfg, _, err := s.Engines.HarnessConfig(ctx, id.EngineID, id.SessionID, id.AssignmentID, id.Generation, id.InputID)
	if err != nil {
		return "", false
	}
	pin, ok := wecomCLIPin(cfg)
	if !ok || !matchesFeishuCLIPin(pin, grant.Binding) {
		return "", false
	}
	credential, err := s.Runtime.Channels.WecomCLIBotCredential(ctx, cfg.WorkspaceID, cfg.AgentID, pin)
	return credential, err == nil
}

func (s *Server) wecomCLIToken(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	grant, valid := decodeFeishuGrant(s.EngineToken+":wecom-cli", raw, time.Now())
	if len(s.EngineToken) < 32 || !ok || !valid || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
		feishuCLIError(w, http.StatusUnauthorized, "WeCom CLI authorization is unavailable")
		return
	}
	if s.Engines == nil || s.Runtime == nil || s.Runtime.Channels == nil {
		feishuCLIError(w, http.StatusServiceUnavailable, "WeCom CLI authorization is unavailable")
		return
	}
	credential, allowed := s.wecomCLICredential(r.Context(), grant)
	if !allowed {
		feishuCLIError(w, http.StatusForbidden, "The employee's WeCom binding or running turn is no longer authorized")
		return
	}
	token, err := integration.IssueWecomCLIToken(r.Context(), credential)
	if err != nil {
		feishuCLIError(w, http.StatusBadGateway, "WeCom robot authorization failed")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"token": token}) //nolint:errcheck // There is no safe retry after starting a credential response.
}
