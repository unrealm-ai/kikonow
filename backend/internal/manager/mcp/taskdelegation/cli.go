package taskdelegation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

// InvokeCLI executes one of the CLI-migrated delegation operations (schedule,
// todo, or trigger_result) using the exact same validation, projection, and
// recovery hints as the MCP adapter.
func InvokeCLI(ctx context.Context, d *manager.Delegation, id manager.DelegationIdentity, op string, cancelSchedule, taskCards bool, rawArgs []byte) (any, int) {
	if d == nil || d.Store == nil {
		return map[string]any{"error": map[string]string{"code": "dependency_unavailable", "message": "委派服务暂时不可用"}}, http.StatusServiceUnavailable
	}
	var args manager.DelegationArgs
	if len(bytes.TrimSpace(rawArgs)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(rawArgs))
		dec.DisallowUnknownFields()
		// Listing is scoped to the current chat. Do not silently ignore a
		// task selector or any other argument from a mutation command.
		if op == "list_todos" {
			var page struct {
				Cursor string `json:"cursor"`
				Limit  int    `json:"limit"`
			}
			if err := dec.Decode(&page); err != nil {
				return map[string]any{"error": map[string]string{"code": "invalid_argument", "message": "请求参数无效"}}, http.StatusBadRequest
			}
			args.Cursor, args.Limit = page.Cursor, page.Limit
		} else if err := dec.Decode(&args); err != nil {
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
	scope, err := resolver.ConversationDelegationSource(ctx, id)
	if err != nil {
		var failure *manager.Error
		if errors.As(err, &failure) {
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
	if scope.ReportOnly {
		return failedToolResult(op, "user_authorization_required", "当前输入没有调用此命令的授权", args, nil, catalog), http.StatusForbidden
	}
	out, err := d.CallAuthorizedModel(ctx, scope, op, args)
	if err == nil {
		out, err = modelTaskResult(out, args.TaskID)
	}
	if err == nil {
		return out, http.StatusOK
	}
	code, status, message := "dependency_unavailable", http.StatusServiceUnavailable, "委派服务暂时不可用"
	var e *manager.Error
	if errors.As(err, &e) {
		code, status, message = e.Code, e.Status, e.Message
	}
	return failedToolResult(op, code, message, args, err, catalog), status
}
