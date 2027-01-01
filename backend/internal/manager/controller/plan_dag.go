package controller

import (
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Server) planDagAndPolicyRoutes(mux *http.ServeMux) {
	tasks := "/api/v1/workspaces/{workspace_id}/tasks/{task_id}"
	mux.HandleFunc("GET "+tasks+"/plan", s.wrap("getTaskPlan", s.getTaskPlan))
	mux.HandleFunc("POST "+tasks+"/plan", s.wrap("saveTaskPlan", s.saveTaskPlan))
	mux.HandleFunc("POST "+tasks+"/steps/dispatch", s.wrap("dispatchSwarmSteps", s.dispatchSwarmSteps))
	mux.HandleFunc("POST "+tasks+"/review-step", s.wrap("dispatchReviewStep", s.dispatchReviewStep))

	agents := "/api/v1/workspaces/{workspace_id}/agents/{agent_id}"
	mux.HandleFunc("GET "+agents+"/resource-policy", s.wrap("getEmployeeResourcePolicy", s.getEmployeeResourcePolicy))
	mux.HandleFunc("PUT "+agents+"/resource-policy", s.wrap("putEmployeeResourcePolicy", s.putEmployeeResourcePolicy))
	mux.HandleFunc("GET "+agents+"/pool-capabilities", s.wrap("listEmployeePoolCapabilities", s.listEmployeePoolCapabilities))
}

func (s *Server) getTaskPlan(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.GetTaskPlan(r.Context(), workspace(r), actor, r.PathValue("task_id"))
	return out, 200, err
}

func (s *Server) saveTaskPlan(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	var in service.SaveTaskPlanInput
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.SaveTaskPlan(r.Context(), workspace(r), actor, r.PathValue("task_id"), in)
	return out, 201, err
}

func (s *Server) dispatchSwarmSteps(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	var in service.DispatchStepsInput
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	items, err := s.Service.DispatchSwarmSteps(r.Context(), workspace(r), actor, r.PathValue("task_id"), in)
	return map[string]any{"items": items}, 201, err
}

func (s *Server) dispatchReviewStep(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	var in service.DispatchReviewStepInput
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.DispatchReviewStep(r.Context(), workspace(r), actor, r.PathValue("task_id"), in)
	return out, 201, err
}

func (s *Server) getEmployeeResourcePolicy(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.GetEmployeeResourcePolicy(r.Context(), workspace(r), actor, r.PathValue("agent_id"))
	return out, 200, err
}

func (s *Server) putEmployeeResourcePolicy(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	var in service.EmployeeResourcePolicyInput
	if err := decode(r, &in); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.PutEmployeeResourcePolicy(r.Context(), workspace(r), actor, r.PathValue("agent_id"), in)
	return out, 200, err
}

func (s *Server) listEmployeePoolCapabilities(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.ListEmployeePoolCapabilities(r.Context(), workspace(r), actor, r.PathValue("agent_id"))
	return out, 200, err
}
