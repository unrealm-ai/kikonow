package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
)

func (s *Server) handleGroupHistory(ctx context.Context, cfg manager.HarnessConfig, grant Grant, action string, rawArgs []byte) (any, int) {
	if s.GroupHistory == nil {
		return errorBody("dependency_unavailable", "群历史服务未配置"), http.StatusServiceUnavailable
	}
	if !hasScope(grant.Scopes, ScopeGroupHistory) || !cfg.EmployeeResourcesAllowed() || cfg.ReportOnly || cfg.ConfirmationOnly ||
		cfg.CardBoundaryCorrection || cfg.ConversationID == "" || cfg.TriggerID != "" {
		return errorBody("group_history_forbidden", "当前轮次无权读取群历史"), http.StatusForbidden
	}
	var op string
	switch action {
	case "contexts":
		op = "list_contexts"
	case "messages":
		op = "read_messages"
	case "query":
		op = "get_query"
	default:
		return errorBody("invalid_argument", "不支持的 group-history 子命令"), http.StatusBadRequest
	}
	var args manager.GroupHistoryArgs
	if len(bytes.TrimSpace(rawArgs)) > 0 {
		dec := json.NewDecoder(bytes.NewReader(rawArgs))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&args); err != nil {
			return errorBody("invalid_argument", "群历史请求参数无效"), http.StatusBadRequest
		}
	}
	id := grant.Identity
	if cfg.Mode != "chat" {
		id.InputID = ""
	}
	out, err := s.GroupHistory.Call(ctx, id, op, args)
	if err == nil {
		return out, http.StatusOK
	}
	code, status, message := "dependency_unavailable", http.StatusServiceUnavailable, "群历史服务暂时不可用"
	var failure *manager.Error
	if errors.As(err, &failure) {
		code, status, message = failure.Code, failure.Status, failure.Message
	}
	return errorBody(code, message), status
}

func (s *Server) handleSpaceHistory(ctx context.Context, cfg manager.HarnessConfig, grant Grant, action string, rawArgs []byte) (any, int) {
	if s.TaskSpaceHistory == nil {
		return errorBody("dependency_unavailable", "任务空间历史服务未配置"), http.StatusServiceUnavailable
	}
	if !hasScope(grant.Scopes, ScopeSpaceHistory) || !cfg.EmployeeResourcesAllowed() || cfg.ReportOnly || cfg.ConfirmationOnly ||
		cfg.CardBoundaryCorrection || !cfg.CardEnabled || cfg.Mode != "task" || cfg.TriggerID == "" || cfg.TaskSpaceID == "" || cfg.WorkAssignmentID != "" {
		return errorBody("task_space_history_forbidden", "当前轮次无权访问任务空间历史"), http.StatusForbidden
	}
	decode := func(dst any) error {
		if len(bytes.TrimSpace(rawArgs)) == 0 {
			return nil
		}
		dec := json.NewDecoder(bytes.NewReader(rawArgs))
		dec.DisallowUnknownFields()
		return dec.Decode(dst)
	}
	spaceID := manager.TaskSpaceHistoryIdentity{
		DelegationIdentity: grant.Identity,
		InputID:            cfg.InputID,
	}
	spaceID.DelegationIdentity.InputID = ""
	var (
		out any
		err error
	)
	switch action {
	case "list":
		var args manager.TaskSpaceHistoryArgs
		if err = decode(&args); err != nil {
			return errorBody("invalid_argument", "请求参数无效"), http.StatusBadRequest
		}
		out, err = s.TaskSpaceHistory.List(ctx, spaceID, args)
	case "get":
		var args manager.TaskSpaceHistoryDetailArgs
		if err = decode(&args); err != nil {
			return errorBody("invalid_argument", "请求参数无效"), http.StatusBadRequest
		}
		out, err = s.TaskSpaceHistory.Get(ctx, spaceID, args)
	case "save":
		var args manager.TaskSpaceHistorySaveArgs
		if err = decode(&args); err != nil {
			return errorBody("invalid_argument", "请求参数无效"), http.StatusBadRequest
		}
		out, err = s.TaskSpaceHistory.Save(ctx, spaceID, args)
	default:
		return errorBody("invalid_argument", "不支持的 space-history 子命令"), http.StatusBadRequest
	}
	if err == nil {
		return out, http.StatusOK
	}
	code, status, message := "dependency_unavailable", http.StatusServiceUnavailable, "任务历史暂时不可用"
	var failure *manager.Error
	if errors.As(err, &failure) {
		code, status, message = failure.Code, failure.Status, failure.Message
	}
	return errorBody(code, message), status
}
