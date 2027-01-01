package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Server) saveCompactionCheckpoint(r *http.Request) (any, int, error) {
	var in service.SaveCompactionCheckpointInput
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.SaveCompactionCheckpoint(r.Context(), r.PathValue("session_id"), in)
	return out, 201, err
}

func (s *Server) latestCompactionCheckpoint(r *http.Request) (any, int, error) {
	out, err := s.Service.LatestCompactionCheckpoint(r.Context(), r.PathValue("session_id"))
	if err != nil {
		return nil, 0, err
	}
	if out == nil {
		return map[string]any{"checkpoint": nil}, 200, nil
	}
	return map[string]any{"checkpoint": out}, 200, nil
}
