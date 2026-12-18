package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"

	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/imagegen"
	platform "github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/videogen"
)

func (s *Server) handleMedia(ctx context.Context, cfg manager.HarnessConfig, grant Grant, action string, rawArgs []byte) (any, int) {
	decode := func(dst any) error {
		dec := json.NewDecoder(bytes.NewReader(rawArgs))
		dec.DisallowUnknownFields()
		return dec.Decode(dst)
	}
	baseID := grant.Identity
	baseID.InputID = ""
	var (
		out any
		err error
	)
	switch action {
	case "image":
		if !hasScope(grant.Scopes, ScopeImage) {
			return errorBody("capability_forbidden", "当前轮次无出图权限"), http.StatusForbidden
		}
		version, ok := DefaultPluginTool(cfg, imagegen.Key, "image_generation", "generate_image")
		if !ok {
			return errorBody("capability_forbidden", "当前任务无出图权限"), http.StatusForbidden
		}
		if s.Images == nil {
			return errorBody("dependency_unavailable", "文生图服务未配置"), http.StatusServiceUnavailable
		}
		var args imagegen.Arguments
		if err = decode(&args); err != nil {
			return errorBody("invalid_argument", "文生图参数无效"), http.StatusBadRequest
		}
		out, err = s.Images.Run(ctx, manager.GenerationScope{DelegationIdentity: baseID, Input: cfg.InputID, Version: version}, args)
	case "edit-image":
		if !hasScope(grant.Scopes, ScopeImageEdit) {
			return errorBody("capability_forbidden", "当前轮次无图片编辑权限"), http.StatusForbidden
		}
		version, ok := DefaultPluginTool(cfg, imagegen.Key, "image_generation", "edit_image")
		if !ok {
			return errorBody("capability_forbidden", "当前任务无图片编辑权限"), http.StatusForbidden
		}
		if s.Images == nil {
			return errorBody("dependency_unavailable", "图片编辑服务未配置"), http.StatusServiceUnavailable
		}
		var args imagegen.EditArguments
		if err = decode(&args); err != nil {
			return errorBody("invalid_argument", "图片编辑参数无效"), http.StatusBadRequest
		}
		out, err = s.Images.Edit(ctx, manager.GenerationScope{DelegationIdentity: baseID, Input: cfg.InputID, Version: version}, args)
	case "video":
		if !hasScope(grant.Scopes, ScopeVideo) {
			return errorBody("capability_forbidden", "当前轮次无视频生成权限"), http.StatusForbidden
		}
		version, ok := DefaultPluginTool(cfg, videogen.Key, "video_generation", "generate_video")
		if !ok {
			return errorBody("capability_forbidden", "当前任务无视频生成权限"), http.StatusForbidden
		}
		if s.Videos == nil {
			return errorBody("dependency_unavailable", "文生视频服务未配置"), http.StatusServiceUnavailable
		}
		var args videogen.Arguments
		if err = decode(&args); err != nil {
			return errorBody("invalid_argument", "文生视频参数无效"), http.StatusBadRequest
		}
		if cfg.Mode == "task" && args.TaskID != "" {
			return errorBody("invalid_argument", "后台任务中不能指定 task_id"), http.StatusBadRequest
		}
		if args.TaskID != "" && !cfg.CardEnabled {
			return errorBody("card_changed", "当前执行不能绑定任务卡"), http.StatusForbidden
		}
		var result videogen.Result
		result, err = s.Videos.RunAndWait(ctx, manager.GenerationScope{DelegationIdentity: baseID, Input: cfg.InputID, Version: version}, args)
		if err == nil {
			switch {
			case result.Error == "video_wait_timeout":
				return result, http.StatusGatewayTimeout
			case result.Status == "failed" || result.Status == "pending_review":
				return result, http.StatusUnprocessableEntity
			}
			return result, http.StatusOK
		}
	default:
		return errorBody("invalid_argument", "不支持的 media 子命令"), http.StatusBadRequest
	}
	if err == nil {
		return out, http.StatusOK
	}
	code, status, message := "dependency_unavailable", http.StatusServiceUnavailable, "生成服务暂时不可用，请使用同一 request_key 查询"
	if action == "video" {
		message = "视频请求结果尚未确认，请保留原 request_key"
	}
	var failure *platform.Error
	if errors.As(err, &failure) {
		code, status, message = failure.Code, failure.Status, failure.Message
	}
	return errorBody(code, message), status
}

func (s *Server) handleXiaohongshu(ctx context.Context, cfg manager.HarnessConfig, actor string, grant Grant, action string, rawArgs []byte) (any, int) {
	if s.Xiaohongshu == nil {
		return errorBody("xiaohongshu_unavailable", "小红书服务未配置"), http.StatusServiceUnavailable
	}
	switch action {
	case "accounts", "propose-comment", "submit-comment":
		if !hasScope(grant.Scopes, ScopeXhsComment) {
			return errorBody("xiaohongshu_forbidden", "本轮授权不包含小红书操作权限"), http.StatusForbidden
		}
	case "propose-note", "submit-note":
		if !hasScope(grant.Scopes, ScopeXhsNote) {
			return errorBody("xiaohongshu_forbidden", "当前场景无小红书发布笔记权限"), http.StatusForbidden
		}
	default:
		return errorBody("invalid_argument", "不支持的 xhs 子命令"), http.StatusBadRequest
	}
	id := grant.Identity
	id.InputID = ""
	return s.Xiaohongshu.CallXiaohongshuCLI(ctx, cfg, actor, id, action, rawArgs)
}
