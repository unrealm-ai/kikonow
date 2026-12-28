package controller

import (
	"net/http"
	"strconv"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (s *Server) projectRoutes(m *http.ServeMux) {
	if s.Projects == nil {
		return
	}
	base := "/api/v1/workspaces/{workspace_id}/projects"
	for pattern, op := range map[string]operation{
		"GET " + base:                           s.projectList,
		"POST " + base:                          s.projectCreate,
		"GET " + base + "/{project_id}":         s.projectGet,
		"PATCH " + base + "/{project_id}":       s.projectUpdate,
		"PUT " + base + "/{project_id}/agents":  s.projectReplaceAgents,
		"PUT " + base + "/{project_id}/plugins": s.projectReplacePlugins,
	} {
		m.HandleFunc(pattern, s.wrap(pattern, op))
	}
}

func (s *Server) projectList(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	pageNum, pageSize, filter, err := projectListParams(r)
	if err != nil {
		return nil, 0, err
	}
	v, err := s.Projects.List(r.Context(), r.PathValue("workspace_id"), a.ID, filter, pageNum, pageSize)
	return v, http.StatusOK, err
}

func projectListParams(r *http.Request) (int, int, service.ProjectListFilter, error) {
	pageNum, pageSize := 1, 50
	var filter service.ProjectListFilter
	for k, vals := range r.URL.Query() {
		if len(vals) != 1 {
			return 0, 0, filter, service.Fail("invalid_filter", 400, "查询参数重复")
		}
		switch k {
		case "q":
			filter.Query = vals[0]
		case "status":
			filter.Status = vals[0]
		case "agent_id":
			filter.AgentID = vals[0]
		case "page":
			v, err := strconv.Atoi(vals[0])
			if err != nil || v < 1 {
				return 0, 0, filter, service.Fail("invalid_filter", 400, "分页参数无效")
			}
			pageNum = v
		case "page_size":
			v, err := strconv.Atoi(vals[0])
			if err != nil || v < 1 || v > 100 {
				return 0, 0, filter, service.Fail("invalid_filter", 400, "分页大小无效")
			}
			pageSize = v
		default:
			return 0, 0, filter, service.Fail("invalid_filter", 400, "未知查询参数")
		}
	}
	return pageNum, pageSize, filter, nil
}

func (s *Server) projectCreate(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var req service.ProjectCreate
	if err = decode(r, &req); err != nil {
		return nil, 0, err
	}
	v, err := s.Projects.Create(r.Context(), r.PathValue("workspace_id"), a.ID, req)
	return v, http.StatusCreated, err
}

func (s *Server) projectGet(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	v, err := s.Projects.Get(r.Context(), r.PathValue("workspace_id"), a.ID, r.PathValue("project_id"))
	return v, http.StatusOK, err
}

func (s *Server) projectUpdate(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var req service.ProjectPatch
	if err = decode(r, &req); err != nil {
		return nil, 0, err
	}
	v, err := s.Projects.Update(r.Context(), r.PathValue("workspace_id"), a.ID, r.PathValue("project_id"), req)
	return v, http.StatusOK, err
}

func (s *Server) projectReplaceAgents(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var req service.ProjectAgentsReplace
	if err = decode(r, &req); err != nil {
		return nil, 0, err
	}
	v, err := s.Projects.ReplaceAgents(r.Context(), r.PathValue("workspace_id"), a.ID, r.PathValue("project_id"), req)
	return v, http.StatusOK, err
}

func (s *Server) projectReplacePlugins(_ http.ResponseWriter, r *http.Request) (any, int, error) {
	a, err := s.actor(r)
	if err != nil {
		return nil, 0, err
	}
	var req service.ProjectPluginsReplace
	if err = decode(r, &req); err != nil {
		return nil, 0, err
	}
	v, err := s.Projects.ReplacePlugins(r.Context(), r.PathValue("workspace_id"), a.ID, r.PathValue("project_id"), req)
	return v, http.StatusOK, err
}
