package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

const maxWebhookBodyBytes = 1 << 20

// Handler accepts external business webhook events, verifies optional route
// signatures/secrets, and delegates conditional routing and durable dispatch to Manager.
type Handler struct {
	Manager *manager.Service
}

func (h Handler) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/webhooks/workspaces/{workspace_id}/events", h.ingest)
}

func (h Handler) ingest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if h.Manager == nil {
		writeError(w, 503, "dependency_unavailable", "事件接收服务未配置")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	r.Body = http.MaxBytesReader(w, r.Body, maxWebhookBodyBytes)
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeError(w, 400, "invalid_argument", "事件正文过大或无法读取")
		return
	}
	sourceKind, eventType, eventID := inferEventHeaders(r)
	sig := r.Header.Get("X-Kiko-Event-Signature")
	if sig == "" {
		sig = r.Header.Get("X-Hub-Signature-256")
	}
	bearer, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	res, err := h.Manager.IngestWorkspaceEvent(ctx, r.PathValue("workspace_id"), manager.IngestWorkspaceEventInput{
		SourceKind:      sourceKind,
		EventType:       eventType,
		ExternalEventID: eventID,
		Payload:         json.RawMessage(raw),
		RawBody:         raw,
		SignatureHeader: sig,
		BearerSecret:    strings.TrimSpace(bearer),
	})
	if err != nil {
		status, code, msg := 503, "dependency_unavailable", "事件处理失败"
		var me *manager.Error
		if errors.As(err, &me) {
			status, code, msg = me.Status, me.Code, me.Message
		}
		writeError(w, status, code, msg)
		return
	}
	w.WriteHeader(202)
	_ = json.NewEncoder(w).Encode(res) //nolint:errcheck // Client disconnect during response write.
}

func inferEventHeaders(r *http.Request) (sourceKind, eventType, eventID string) {
	q := r.URL.Query()
	sourceKind = strings.TrimSpace(q.Get("source"))
	eventType = strings.TrimSpace(q.Get("event_type"))
	eventID = strings.TrimSpace(r.Header.Get("X-Kiko-Event-ID"))
	if gh := strings.TrimSpace(r.Header.Get("X-GitHub-Event")); gh != "" {
		if sourceKind == "" {
			sourceKind = "github"
		}
		if eventType == "" {
			eventType = gh
		}
		if eventID == "" {
			eventID = strings.TrimSpace(r.Header.Get("X-GitHub-Delivery"))
		}
	}
	if gl := strings.TrimSpace(r.Header.Get("X-Gitlab-Event")); gl != "" {
		if sourceKind == "" {
			sourceKind = "gitlab"
		}
		if eventType == "" {
			eventType = gl
		}
	}
	if hdrType := strings.TrimSpace(r.Header.Get("X-Kiko-Event-Type")); hdrType != "" && eventType == "" {
		eventType = hdrType
	}
	if sourceKind == "" {
		sourceKind = "webhook"
	}
	return sourceKind, eventType, eventID
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{ //nolint:errcheck // Client disconnect during error response.
		"error": map[string]string{"code": code, "message": message},
	})
}
