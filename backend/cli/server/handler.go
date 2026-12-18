package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	platformmcp "github.com/unrealm-ai/kikoteam/backend/internal/manager/mcp/platform"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/imagegen"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/videogen"
)

// XiaohongshuInvoker delegates Xiaohongshu CLI actions to the manager controller's
// existing proposal/dispatch state machine without duplicating media validation.
type XiaohongshuInvoker interface {
	CallXiaohongshuCLI(ctx context.Context, cfg manager.HarnessConfig, actor string, id manager.DelegationIdentity, action string, rawArgs []byte) (any, int)
}

// Server handles all `/api/internal/v1/kiko-cli/{group}/{action}` calls from
// the Sandbox Runner's local CLI proxy.
type Server struct {
	Secret           string
	Engines          manager.EngineStore
	Delegation       *manager.Delegation
	GroupHistory     *manager.GroupHistoryRuntime
	TaskSpaceHistory *manager.TaskSpaceHistory
	EmployeeTools    *platformmcp.Tools
	Images           *imagegen.Service
	Videos           *videogen.Service
	Xiaohongshu      XiaohongshuInvoker
	Logger           *slog.Logger
}

// Routes mounts the unified internal CLI endpoint on mux.
func (s *Server) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/internal/v1/kiko-cli/{group}/{action}", s.handle)
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	requestID := manager.NewID()
	w.Header().Set("X-Request-ID", requestID)
	rawToken, hasBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !hasBearer || r.Header.Get("Origin") != "" || r.Header.Get("Cookie") != "" {
		writeJSON(w, http.StatusUnauthorized, errorBody("unauthenticated", "kiko CLI 授权无效"))
		return
	}
	grant, valid := DecodeGrant(s.Secret, rawToken, time.Now())
	if !valid {
		writeJSON(w, http.StatusUnauthorized, errorBody("unauthenticated", "kiko CLI 授权无效或已过期"))
		return
	}
	if s.Engines == nil {
		writeJSON(w, http.StatusServiceUnavailable, errorBody("dependency_unavailable", "执行模块未配置"))
		return
	}
	group := r.PathValue("group")
	action := r.PathValue("action")
	timeout := routeTimeout(group, action)
	if timeout > 60*time.Second {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(timeout + 10*time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			writeJSON(w, http.StatusServiceUnavailable, errorBody("dependency_unavailable", "服务端写超时配置失败"))
			return
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	rawArgs, err := io.ReadAll(r.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeJSON(w, http.StatusRequestEntityTooLarge, errorBody("payload_too_large", "请求体过大"))
			return
		}
		writeJSON(w, http.StatusBadRequest, errorBody("invalid_argument", "无法读取请求参数"))
		return
	}
	id := grant.Identity
	cfg, actor, err := s.Engines.HarnessConfig(ctx, id.EngineID, id.SessionID, id.AssignmentID, id.Generation, id.InputID)
	if err != nil {
		writeJSON(w, http.StatusForbidden, errorBody("cli_turn_unauthorized", "当前执行轮次已结束或无权调用 kiko CLI"))
		return
	}
	out, status := s.dispatch(ctx, cfg, actor, grant, group, action, rawArgs)
	if status >= 500 && s.Logger != nil {
		s.Logger.Warn("Kiko CLI operation failed", "event", "kiko_cli.failed", "group", group, "action", action, "status", status, "trace_id", requestID)
	}
	writeJSON(w, status, out)
}

func routeTimeout(group, action string) time.Duration {
	switch group {
	case "media":
		if action == "video" {
			return videogen.CLIWaitTimeout + 10*time.Second
		}
		return 330 * time.Second
	case "xhs":
		return 445 * time.Second
	default:
		return 20 * time.Second
	}
}

func (s *Server) dispatch(ctx context.Context, cfg manager.HarnessConfig, actor string, grant Grant, group, action string, rawArgs []byte) (any, int) {
	switch group {
	case "schedule", "todo", "trigger":
		return s.handleDelegation(ctx, cfg, grant, group, action, rawArgs)
	case "employee":
		return s.handleEmployee(ctx, cfg, actor, grant, action, rawArgs)
	case "group-history":
		return s.handleGroupHistory(ctx, cfg, grant, action, rawArgs)
	case "space-history":
		return s.handleSpaceHistory(ctx, cfg, grant, action, rawArgs)
	case "media":
		return s.handleMedia(ctx, cfg, grant, action, rawArgs)
	case "xhs":
		return s.handleXiaohongshu(ctx, cfg, actor, grant, action, rawArgs)
	default:
		return errorBody("invalid_argument", "未知命令组"), http.StatusBadRequest
	}
}

func errorBody(code, message string) map[string]any {
	return map[string]any{"error": map[string]string{"code": code, "message": message}}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Debug("Could not write kiko CLI response", "status", status)
	}
}
