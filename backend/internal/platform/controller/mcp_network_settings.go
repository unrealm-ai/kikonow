package controller

import (
	"context"
	"net/http"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type mcpNetworkSettings interface {
	Admin(context.Context, string) (service.MCPNetworkSettings, error)
	Save(context.Context, string, service.MCPNetworkSettingsPatch) (service.MCPNetworkSettings, error)
}

func (s *Server) mcpNetworkSettingsRoutes(m *http.ServeMux) {
	if s.MCPNetwork == nil {
		return
	}
	for path, op := range map[string]operation{
		"GET /api/v1/platform/mcp-network-settings":   s.readMCPNetworkSettings,
		"PATCH /api/v1/platform/mcp-network-settings": s.saveMCPNetworkSettings,
	} {
		m.HandleFunc(path, s.wrap(path, op))
	}
}
func (s *Server) readMCPNetworkSettings(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.MCPNetwork.Admin(r.Context(), a.ID)
	return out, http.StatusOK, err
}
func (s *Server) saveMCPNetworkSettings(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var patch service.MCPNetworkSettingsPatch
	if err = decode(r, &patch); err != nil {
		return nil, 0, err
	}
	out, err := s.MCPNetwork.Save(r.Context(), a.ID, patch)
	return out, http.StatusOK, err
}
