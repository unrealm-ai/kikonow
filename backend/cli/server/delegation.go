package server

import (
	"context"
	"net/http"

	"github.com/unrealm-ai/kikoteam/backend/internal/manager/mcp/taskdelegation"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

func (s *Server) handleDelegation(ctx context.Context, cfg manager.HarnessConfig, grant Grant, group, action string, rawArgs []byte) (any, int) {
	if cfg.Mode != "chat" || !cfg.EmployeeResourcesAllowed() || cfg.ReportOnly || cfg.ConfirmationOnly || cfg.CardBoundaryCorrection {
		return errorBody("user_authorization_required", "当前会话轮次无权调用此命令"), http.StatusForbidden
	}
	var op string
	var requiredScope string
	cancelSchedule := false
	switch group {
	case "schedule":
		requiredScope = ScopeSchedule
		switch action {
		case "list":
			op = "list_scheduled_tasks"
		case "create":
			op = "create_scheduled_task"
		case "update":
			op = "update_scheduled_task"
		case "cancel":
			op = "update_scheduled_task"
			cancelSchedule = true
		default:
			return errorBody("invalid_argument", "不支持的 schedule 子命令"), http.StatusBadRequest
		}
	case "todo":
		requiredScope = ScopeTodo
		switch action {
		case "list":
			op = "list_todos"
		case "create":
			op = "create_todo"
		case "start":
			op = "start_todo"
		case "update":
			op = "supplement_todo"
		case "cancel":
			op = "cancel_todo"
		default:
			return errorBody("invalid_argument", "不支持的 todo 子命令"), http.StatusBadRequest
		}
	case "trigger":
		if action != "result" {
			return errorBody("invalid_argument", "不支持的 trigger 子命令"), http.StatusBadRequest
		}
		if !cfg.ChatCatalogGroup {
			return errorBody("user_authorization_required", "仅群聊会话支持查询触发器结果"), http.StatusForbidden
		}
		requiredScope = ScopeTriggerResult
		op = "get_trigger_run_result"
	default:
		return errorBody("invalid_argument", "不支持的命令组"), http.StatusBadRequest
	}
	if !hasScope(grant.Scopes, requiredScope) {
		return errorBody("user_authorization_required", "本轮授权不包含此命令"), http.StatusForbidden
	}
	taskCards := cfg.ChatCatalogChannel || !cfg.ChatCatalogGroup
	return taskdelegation.InvokeCLI(ctx, s.Delegation, grant.Identity, op, cancelSchedule, taskCards, rawArgs)
}
