package controller

import (
	"net/http"
	"net/url"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

const localFirstRunLogin = "POST /api/v1/auth/local-first-run"

func (s *Server) localFirstRunRoutes(m *http.ServeMux) {
	if s.LocalFirstRun == nil {
		return
	}
	m.HandleFunc(localFirstRunLogin, s.wrap(localFirstRunLogin, s.redeemLocalFirstRun))
}

func (s *Server) localFirstRunBrowser(r *http.Request) bool {
	u, err := url.Parse(s.Origin)
	return s.LocalFirstRun != nil && err == nil && r.Host == u.Host &&
		(r.Method == http.MethodGet || r.Header.Get("Origin") == s.Origin)
}

func (s *Server) redeemLocalFirstRun(w http.ResponseWriter, r *http.Request) (any, int, error) {
	if !s.localFirstRunBrowser(r) {
		return nil, 0, service.Fail("not_found", 404, "接口不存在")
	}
	var req struct {
		Token string `json:"token"`
	}
	if err := decode(r, &req); err != nil {
		return nil, 0, err
	}
	auth, err := s.LocalFirstRun.Redeem(r.Context(), req.Token)
	if err != nil {
		return nil, 0, err
	}
	s.cookie(w, r, auth)
	return nil, http.StatusNoContent, nil
}
