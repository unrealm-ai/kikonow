package taskdelegation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

// InvokeCLI routes the schedule commands through the authenticated chat scope.
func InvokeCLI(ctx context.Context, d *manager.Delegation, id manager.DelegationIdentity, op string, cancelSchedule, taskCards bool, rawArgs []byte) (any, int) {
	switch op {
	case "list_scheduled_tasks", "create_scheduled_task", "update_scheduled_task":
	default:
		return map[string]any{"error": map[string]string{"code": "invalid_argument", "message": "不支持的计划操作"}}, http.StatusBadRequest
	}
	if d == nil || d.Store == nil {
		return map[string]any{"error": map[string]string{"code": "dependency_unavailable", "message": "委派服务暂时不可用"}}, http.StatusServiceUnavailable
	}
	var args manager.DelegationArgs
	if len(bytes.TrimSpace(rawArgs)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(rawArgs))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&args); err != nil {
			return map[string]any{"error": map[string]string{"code": "invalid_argument", "message": "请求参数无效"}}, http.StatusBadRequest
		}
	}
	if cancelSchedule {
		args.Cancel = true
	}
	catalog := recoveryCatalog{}
	if taskCards {
		catalog = recoveryCatalog{get: "task_card_get", list: "task_card_list"}
	}
	resolver, ok := d.Store.(interface {
		ConversationDelegationSource(context.Context, manager.DelegationIdentity) (manager.DelegationScope, error)
	})
	if !ok {
		return failedToolResult(op, "dependency_unavailable", "委派服务暂时不可用", args, nil, catalog), http.StatusServiceUnavailable
	}
	var scope manager.DelegationScope
	var err error
	if followup, ok := d.Store.(interface {
		ScheduleDelegationSource(context.Context, manager.DelegationIdentity) (manager.DelegationScope, error)
	}); ok {
		scope, err = followup.ScheduleDelegationSource(ctx, id)
	} else {
		scope, err = resolver.ConversationDelegationSource(ctx, id)
	}
	if err != nil {
		if failure, ok := errors.AsType[*manager.Error](err); ok {
			if failure.Code == "delegation_input_changed" {
				return failedToolResult(op, "delegation_input_changed", "当前消息授权已变化。本次操作未执行，不需要重新登录渠道。", args, err, catalog), http.StatusConflict
			}
			if failure.Code == "resource_not_found" || failure.Code == "access_revoked" {
				return failedToolResult(op, "user_authorization_required", "当前消息已不可执行此操作，不需要重新登录渠道。", args, err, catalog), http.StatusForbidden
			}
			return failedToolResult(op, failure.Code, failure.Message, args, err, catalog), failure.Status
		}
		return failedToolResult(op, "unauthenticated", "执行授权不可用", args, err, catalog), http.StatusUnauthorized
	}
	out, err := d.CallScheduleModel(ctx, scope, op, args)
	if err == nil {
		out, err = modelTaskResult(out, args.TaskID)
	}
	if err == nil {
		return out, http.StatusOK
	}
	code, status, message := "dependency_unavailable", http.StatusServiceUnavailable, "委派服务暂时不可用"
	if e, ok := errors.AsType[*manager.Error](err); ok {
		code, status, message = e.Code, e.Status, e.Message
	}
	return failedToolResult(op, code, message, args, err, catalog), status
}
