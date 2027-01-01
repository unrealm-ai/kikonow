package controller

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func (s *Server) wecomPermissionHealthRoutes(m *http.ServeMux) {
	p := "/api/v1/workspaces/{workspace_id}/agents/{agent_id}/channels/wecom/permission-health"
	h := func(_ http.ResponseWriter, r *http.Request) (any, int, error) {
		a, e := s.actor(r)
		if e != nil {
			return nil, 0, e
		}
		if s.WecomPermissionHealth == nil {
			return nil, 503, service.Fail("dependency_unavailable", 503, "企微权限检测不可用")
		}
		refresh := r.Method == http.MethodPost
		if refresh {
			var q struct{}
			if e = decode(r, &q); e != nil {
				return nil, 400, e
			}
		}
		result, e := s.WecomPermissionHealth.Read(r.Context(), r.PathValue("workspace_id"), a.ID, r.PathValue("agent_id"), refresh)
		return result, 200, e
	}
	m.HandleFunc("GET "+p, s.wrap("getWecomPermissionHealth", h))
	m.HandleFunc("POST "+p, s.wrap("refreshWecomPermissionHealth", h))
}

func WecomPermissionHealthInternalRoutes(m *http.ServeMux, store service.WecomPermissionHealthStore, token string) {
	h := func(action string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			if !hubPermissionCheckAuthorized(r, token) {
				w.WriteHeader(401)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
			var out any
			var e error
			switch action {
			case "claim":
				var q struct{}
				if e = decode(r, &q); e == nil {
					var items []service.WecomPermissionHealthJob
					items, e = store.Claim(r.Context())
					out = map[string]any{"items": items}
				}
			case "authorize-history":
				var q service.WecomPermissionHealthJob
				if e = decode(r, &q); e == nil {
					e = store.AuthorizeHistory(r.Context(), q)
					out = map[string]bool{"accepted": e == nil}
				}
			case "complete":
				var q service.WecomPermissionHealthCompletion
				if e = decode(r, &q); e == nil {
					e = store.Complete(r.Context(), q)
					out = map[string]bool{"accepted": e == nil}
				}
			case "observe":
				var q service.WecomPermissionObservation
				if e = decode(r, &q); e == nil {
					e = store.Observe(r.Context(), q)
					out = map[string]bool{"accepted": e == nil}
				}
			}
			if e != nil {
				status, code := 503, "permission_health_unavailable"
				if se, ok := errors.AsType[*service.Error](e); ok {
					status, code = se.Status, se.Code
				}
				w.WriteHeader(status)
				out = map[string]any{"error": map[string]string{"code": code}}
			}
			if err := json.NewEncoder(w).Encode(out); err != nil {
				return
			}
		}
	}
	base := "/api/internal/v1/wecom-permission-health"
	m.HandleFunc("POST "+base+"/claim", h("claim"))
	m.HandleFunc("POST "+base+"/authorize-history", h("authorize-history"))
	m.HandleFunc("POST "+base+"/complete", h("complete"))
	m.HandleFunc("POST "+base+"/observe", h("observe"))
}

func hubPermissionCheckAuthorized(r *http.Request, token string) bool {
	return len(token) >= 32 && r.Header.Get("Cookie") == "" && r.Header.Get("Origin") == "" &&
		subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) == 1
}
