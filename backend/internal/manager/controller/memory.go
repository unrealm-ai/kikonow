package controller

import (
	"net/http"
	"strconv"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Server) memoryRoutes(mux *http.ServeMux) {
	agents := "/api/v1/workspaces/{workspace_id}/agents/{agent_id}"
	mux.HandleFunc("GET "+agents+"/memories", s.wrap("listEmployeeMemories", s.listEmployeeMemories))
	mux.HandleFunc("POST "+agents+"/memories", s.wrap("upsertEmployeeMemory", s.upsertEmployeeMemory))
	mux.HandleFunc("DELETE "+agents+"/memories/{memory_id}", s.wrap("deleteEmployeeMemory", s.deleteEmployeeMemory))
	mux.HandleFunc("GET "+agents+"/memory-tasks", s.wrap("recallEmployeeTaskMemories", s.recallEmployeeTaskMemories))
	mux.HandleFunc("GET "+agents+"/org-lookup", s.wrap("lookupWorkspaceOrg", s.lookupWorkspaceOrg))
}

func parseOptionalLimit(raw string, def int) (int, error) {
	if raw == "" {
		return def, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > 100 {
		return 0, service.Fail("invalid_argument", 400, "limit 参数无效")
	}
	return n, nil
}

func (s *Server) listEmployeeMemories(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r, "q", "kind", "limit"); err != nil {
		return nil, 400, err
	}
	lim, err := parseOptionalLimit(r.URL.Query().Get("limit"), 30)
	if err != nil {
		return nil, 400, err
	}
	items, err := s.Service.SearchEmployeeMemories(r.Context(), workspace(r), actor, r.PathValue("agent_id"), service.MemorySearchQuery{
		Query:      r.URL.Query().Get("q"),
		MemoryKind: r.URL.Query().Get("kind"),
		Limit:      lim,
	})
	return map[string]any{"items": items}, 200, err
}

func (s *Server) upsertEmployeeMemory(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	var in service.RememberMemoryInput
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.UpsertEmployeeMemory(r.Context(), workspace(r), actor, r.PathValue("agent_id"), in)
	return out, 201, err
}

func (s *Server) deleteEmployeeMemory(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	err := s.Service.DeleteEmployeeMemory(r.Context(), workspace(r), actor, r.PathValue("agent_id"), r.PathValue("memory_id"))
	return map[string]bool{"deleted": err == nil}, 200, err
}

func (s *Server) recallEmployeeTaskMemories(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r, "q", "limit"); err != nil {
		return nil, 400, err
	}
	lim, err := parseOptionalLimit(r.URL.Query().Get("limit"), 10)
	if err != nil {
		return nil, 400, err
	}
	items, err := s.Service.RecallEmployeeTaskMemories(r.Context(), workspace(r), actor, r.PathValue("agent_id"), r.URL.Query().Get("q"), lim)
	return map[string]any{"items": items}, 200, err
}

func (s *Server) lookupWorkspaceOrg(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r, "q", "kind", "limit"); err != nil {
		return nil, 400, err
	}
	lim, err := parseOptionalLimit(r.URL.Query().Get("limit"), 15)
	if err != nil {
		return nil, 400, err
	}
	out, err := s.Service.LookupWorkspaceOrg(r.Context(), workspace(r), actor, r.URL.Query().Get("q"), r.URL.Query().Get("kind"), lim)
	return out, 200, err
}
