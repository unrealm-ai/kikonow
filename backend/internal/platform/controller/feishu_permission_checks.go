package controller

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func FeishuPermissionCheckInternalRoutes(m *http.ServeMux, setup *service.FeishuSetupService, token string) {
	m.HandleFunc("POST /api/internal/v1/feishu-permission-checks/run-next", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if !hubPermissionCheckAuthorized(r, token) {
			writeFeishuPermissionCheckError(w, http.StatusUnauthorized, "unauthenticated")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		var input struct{}
		if err := decode(r, &input); err != nil {
			writeFeishuPermissionCheckError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 72*time.Second)
		defer cancel()
		checked, err := setup.CheckNextBinding(ctx)
		if err != nil {
			writeFeishuPermissionCheckError(w, http.StatusServiceUnavailable, "permission_health_unavailable")
			return
		}
		if err := json.NewEncoder(w).Encode(map[string]bool{"checked": checked}); err != nil {
			return
		}
	})
}

func writeFeishuPermissionCheckError(w http.ResponseWriter, status int, code string) {
	requestID := service.NewID()
	w.Header().Set("X-Request-ID", requestID)
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{
		"code": code, "message": http.StatusText(status), "request_id": requestID,
	}}); err != nil {
		return
	}
}
