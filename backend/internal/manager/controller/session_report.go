package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Server) sessionReport(r *http.Request, actor string) (any, int, error) {
	v, err := s.Service.SessionReport(r.Context(), workspace(r), actor, sessionID(r))
	return v, http.StatusOK, err
}
func (s *Server) sessionArtifacts(r *http.Request, actor string) (any, int, error) {
	n, err := limit(r)
	if err != nil {
		return nil, 400, err
	}
	v, err := s.Service.SessionArtifacts(r.Context(), workspace(r), actor, sessionID(r), r.URL.Query().Get("cursor"), n)
	return v, http.StatusOK, err
}
func (s *Server) sessionOutput(r *http.Request, actor string) (any, int, error) {
	name := r.PathValue("name")
	data, err := s.Service.SessionOutput(r.Context(), workspace(r), actor, sessionID(r), name)
	if err != nil {
		return nil, 0, err
	}
	return artifactContent{file: service.Artifact{Name: name}, data: data}, http.StatusOK, nil
}
