package controller

import (
	"context"
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

type workspaceSuperAgentStore interface {
	WorkspaceChannels(ctx context.Context, workspace, actor string) (service.WorkspaceChannelsOverview, error)
	EnsureWorkspaceAssistant(ctx context.Context, workspace, actor string) (service.EnsureSuperAgentResult, error)
	ResolveWorkspaceAssistant(ctx context.Context, workspace, actor string) (string, error)
}

func (s *Server) superAgentStore() workspaceSuperAgentStore {
	store, _ := s.Assistants.(workspaceSuperAgentStore)
	return store
}

func (s *Server) workspaceChannelRoutes(m *http.ServeMux) {
	if s.superAgentStore() == nil {
		return
	}
	base := "/api/v1/workspaces/{workspace_id}"
	m.HandleFunc("GET "+base+"/channels", s.wrap("GET "+base+"/channels", s.workspaceChannelsList))
	m.HandleFunc("POST "+base+"/super-agent/ensure", s.wrap("POST "+base+"/super-agent/ensure", s.workspaceSuperAgentEnsure))
	if s.Channels == nil {
		return
	}
	p := base + "/channels/{provider}"
	m.HandleFunc("GET "+p, s.wrap("GET "+p, s.workspaceChannelGet))
	m.HandleFunc("PUT "+p, s.wrap("PUT "+p, s.workspaceChannelPut))
	m.HandleFunc("POST "+p+"/test-connection", s.wrap("POST "+p+"/test-connection", s.workspaceChannelTestCredentials))
}

func (s *Server) workspaceChannelsList(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	v, err := s.superAgentStore().WorkspaceChannels(r.Context(), r.PathValue("workspace_id"), a.ID)
	return v, http.StatusOK, err
}

func (s *Server) workspaceSuperAgentEnsure(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	if err = decodeEmpty(r); err != nil {
		return nil, 0, err
	}
	v, err := s.superAgentStore().EnsureWorkspaceAssistant(r.Context(), r.PathValue("workspace_id"), a.ID)
	return v, http.StatusOK, err
}

func (s *Server) workspaceChannelGet(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	ws := r.PathValue("workspace_id")
	agentID, err := s.superAgentStore().ResolveWorkspaceAssistant(r.Context(), ws, a.ID)
	if err != nil {
		return nil, 0, err
	}
	provider := r.PathValue("provider")
	if values, exists := r.URL.Query()["include_rebind_impact"]; exists {
		if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
			return nil, 0, service.Fail("invalid_request", 400, "换绑影响查询参数无效")
		}
		if values[0] == "true" {
			v, e := s.Channels.ProviderWithRebindImpact(r.Context(), ws, a.ID, agentID, provider)
			return v, http.StatusOK, e
		}
	}
	v, err := s.Channels.ObservedProvider(r.Context(), ws, a.ID, agentID, provider)
	return v, http.StatusOK, err
}

func (s *Server) workspaceChannelPut(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	ws := r.PathValue("workspace_id")
	agentID, err := s.superAgentStore().ResolveWorkspaceAssistant(r.Context(), ws, a.ID)
	if err != nil {
		return nil, 0, err
	}
	var q struct {
		TestReceipt     string  `json:"test_receipt,omitempty"`
		ConfirmedImpact bool    `json:"confirmed_impact,omitempty"`
		Version         int64   `json:"version"`
		AppID           string  `json:"app_id"`
		AppSecret       *string `json:"app_secret,omitempty"`
		Enabled         bool    `json:"enabled"`
	}
	if err = decode(r, &q); err != nil {
		return nil, 0, err
	}
	v, err := s.Channels.PutManual(r.Context(), ws, a.ID, agentID, r.PathValue("provider"), service.ChannelPut{
		Version:   q.Version,
		AppID:     q.AppID,
		AppSecret: q.AppSecret,
		Enabled:   q.Enabled,
		History:   service.ChannelHistory{Limit: 20},
		Access:    service.ChannelAccess{Mode: "allowlist"},
	}, q.TestReceipt, q.ConfirmedImpact)
	return v, http.StatusOK, err
}

func (s *Server) workspaceChannelTestCredentials(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	ws := r.PathValue("workspace_id")
	agentID, err := s.superAgentStore().ResolveWorkspaceAssistant(r.Context(), ws, a.ID)
	if err != nil {
		return nil, 0, err
	}
	var q service.ChannelCredentialTest
	if err = decode(r, &q); err != nil {
		return nil, 0, err
	}
	v, err := s.Channels.TestCredentials(r.Context(), ws, a.ID, agentID, r.PathValue("provider"), q)
	return v, http.StatusOK, err
}
