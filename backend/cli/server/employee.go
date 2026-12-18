package server

import (
	"context"
	"net/http"

	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func (s *Server) handleEmployee(ctx context.Context, cfg manager.HarnessConfig, actor string, grant Grant, action string, rawArgs []byte) (any, int) {
	if s.EmployeeTools == nil {
		return errorBody("employee_management_unavailable", "员工管理服务未配置"), http.StatusServiceUnavailable
	}
	if !cfg.EmployeeResourcesAllowed() || cfg.ReportOnly || cfg.ConfirmationOnly || cfg.CardBoundaryCorrection ||
		!cfg.EmployeeManagementEligible || actor == "" || (cfg.Mode == "task" && cfg.WorkRole != "" && cfg.WorkRole != "ordinary") {
		return errorBody("employee_management_forbidden", "当前轮次无员工管理权限"), http.StatusForbidden
	}
	assistant := cfg.KikoAssistant && cfg.ChannelPrincipalID == nil
	if assistant && !hasScope(grant.Scopes, ScopeEmployeeFull) {
		return errorBody("employee_management_forbidden", "本轮授权不包含完整员工管理权限"), http.StatusForbidden
	}
	if !assistant && !hasScope(grant.Scopes, ScopeEmployeeSelf) {
		return errorBody("employee_management_forbidden", "本轮授权不包含员工自助管理权限"), http.StatusForbidden
	}
	id := grant.Identity
	caller := platform.EmployeeManagementCaller{
		Workspace:  cfg.WorkspaceID,
		Actor:      actor,
		Employee:   cfg.AgentID,
		Input:      cfg.InputID,
		Channel:    cfg.ChannelPrincipalID != nil,
		Session:    id.SessionID,
		Engine:     id.EngineID,
		Assignment: id.AssignmentID,
		Generation: id.Generation,
	}
	return s.EmployeeTools.Call(ctx, caller, assistant, action, rawArgs)
}
