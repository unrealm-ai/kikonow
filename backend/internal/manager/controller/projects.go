package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Server) projectTaskRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/workspaces/{workspace_id}/projects/{project_id}/tasks", s.wrap("createProjectTask", s.createProjectTask))
}

func (s *Server) createProjectTask(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, http.StatusBadRequest, err
	}
	if len(r.Header.Values("Idempotency-Key")) != 1 {
		return nil, http.StatusBadRequest, service.Fail("invalid_request", http.StatusBadRequest, "请提供 Idempotency-Key")
	}
	var req service.CreateProjectTask
	if err := decode(r, &req); err != nil {
		return nil, http.StatusBadRequest, err
	}
	v, replay, err := s.Service.CreateProjectTask(r.Context(), workspace(r), actor, r.PathValue("project_id"), r.Header.Get("Idempotency-Key"), req)
	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	return receipt{Value: v, Replay: replay, Location: "/api/v1/workspaces/" + workspace(r) + "/tasks/" + v.TaskID}, status, err
}
