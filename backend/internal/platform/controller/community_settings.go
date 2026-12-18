package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

const (
	communityPublicPath        = "/api/v1/community"
	communityAdminSettingsPath = "/api/v1/platform/community-settings"
)

func (s *Server) communitySettingsRoutes(m *http.ServeMux) {
	if s.Community == nil {
		return
	}
	m.HandleFunc("GET "+communityPublicPath, s.wrap("GET "+communityPublicPath, s.getPublicCommunity))
	m.HandleFunc("GET "+communityAdminSettingsPath, s.wrap("GET "+communityAdminSettingsPath, s.getCommunitySettings))
	m.HandleFunc("PATCH "+communityAdminSettingsPath, s.wrap("PATCH "+communityAdminSettingsPath, s.patchCommunitySettings))
}

func (s *Server) getPublicCommunity(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	out, err := s.Community.GetPublic(r.Context())
	return out, http.StatusOK, err
}

func (s *Server) getCommunitySettings(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.Community.Get(r.Context(), actor.ID)
	return out, http.StatusOK, err
}

func (s *Server) patchCommunitySettings(w http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var patch service.CommunitySettingsPatch
	if err := decode(r, &patch); err != nil {
		return nil, 0, err
	}
	out, err := s.Community.Save(r.Context(), actor.ID, patch)
	if err == nil && s.Logger != nil {
		s.Logger.InfoContext(r.Context(), "Platform community settings saved",
			"event", "platform.community_updated",
			"trace_id", w.Header().Get("X-Request-ID"),
			"actor_id", actor.ID,
			"version", out.Version,
			"enabled", out.Enabled,
			"groups_count", len(out.Groups),
			"contacts_count", len(out.Contacts),
		)
	}
	return out, http.StatusOK, err
}
