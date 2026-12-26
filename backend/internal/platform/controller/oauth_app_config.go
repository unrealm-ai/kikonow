package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (s *Server) oauthAppRoutes(m *http.ServeMux) {
	if s.OAuthApps == nil {
		return
	}
	const githubPath = "/api/v1/platform/oauth-apps/github"
	m.HandleFunc("GET "+githubPath, s.wrap("GET "+githubPath, s.gitHubOAuthApp))
	m.HandleFunc("PATCH "+githubPath, s.wrap("PATCH "+githubPath, s.patchGitHubOAuthApp))

	const wechatPath = "/api/v1/platform/oauth-apps/wechat"
	m.HandleFunc("GET "+wechatPath, s.wrap("GET "+wechatPath, s.wechatOAuthApp))
	m.HandleFunc("PATCH "+wechatPath, s.wrap("PATCH "+wechatPath, s.patchWechatOAuthApp))
}

func (s *Server) gitHubOAuthApp(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.OAuthApps.GitHubStatus(r.Context(), actor.ID)
	return out, 200, err
}

func (s *Server) patchGitHubOAuthApp(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var p service.OAuthAppPatch
	if err = decode(r, &p); err != nil {
		return nil, 0, err
	}
	out, err := s.OAuthApps.UpdateGitHub(r.Context(), actor.ID, p)
	return out, 200, err
}

func (s *Server) wechatOAuthApp(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	out, err := s.OAuthApps.WechatStatus(r.Context(), actor.ID)
	return out, 200, err
}

func (s *Server) patchWechatOAuthApp(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	actor, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var p service.OAuthAppPatch
	if err = decode(r, &p); err != nil {
		return nil, 0, err
	}
	out, err := s.OAuthApps.UpdateWechat(r.Context(), actor.ID, p)
	return out, 200, err
}
