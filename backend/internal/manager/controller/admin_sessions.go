package controller

import (
	"net/http"
	"strconv"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func (s *Server) adminSessionRoutes(mux *http.ServeMux) {
	base := "/api/v1/platform/sessions"
	mux.HandleFunc("GET "+base, s.wrap("listPlatformAdminSessions", s.listPlatformAdminSessions))
	mux.HandleFunc("GET "+base+"/{session_id}", s.wrap("getPlatformAdminSession", s.getPlatformAdminSession))
	mux.HandleFunc("GET "+base+"/{session_id}/events", s.wrap("listPlatformAdminSessionEvents", s.listPlatformAdminSessionEvents))
}

func parseAdminTime(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return nil, service.Fail("invalid_argument", 400, "时间参数格式无效")
	}
	u := t.UTC()
	return &u, nil
}

func (s *Server) listPlatformAdminSessions(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r, "account_id", "conversation_id", "q", "mode", "source", "status", "from", "to", "cursor", "limit"); err != nil {
		return nil, 400, err
	}
	q := r.URL.Query()
	var pageSize int
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return nil, 400, service.Fail("invalid_argument", 400, "分页大小无效")
		}
		pageSize = n
	}
	from, err := parseAdminTime(q.Get("from"))
	if err != nil {
		return nil, 400, err
	}
	to, err := parseAdminTime(q.Get("to"))
	if err != nil {
		return nil, 400, err
	}
	out, err := s.Service.ListAdminSessions(r.Context(), actor, q.Get("cursor"), service.AdminSessionFilter{
		AccountID:      q.Get("account_id"),
		ConversationID: q.Get("conversation_id"),
		Q:              q.Get("q"),
		Mode:           q.Get("mode"),
		Source:         q.Get("source"),
		Status:         q.Get("status"),
		From:           from,
		To:             to,
		Limit:          pageSize,
	})
	return out, 200, err
}

func (s *Server) getPlatformAdminSession(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r); err != nil {
		return nil, 400, err
	}
	out, err := s.Service.GetAdminSession(r.Context(), actor, sessionID(r))
	return out, 200, err
}

func (s *Server) listPlatformAdminSessionEvents(r *http.Request, actor string) (any, int, error) {
	if err := taskQuery(r, "turn_id", "direction", "cursor", "limit"); err != nil {
		return nil, 400, err
	}
	n, err := limit(r)
	if err != nil {
		return nil, 400, err
	}
	q := r.URL.Query()
	out, err := s.Service.ListAdminSessionEvents(r.Context(), actor, sessionID(r), q.Get("turn_id"), q.Get("direction"), q.Get("cursor"), n)
	return out, 200, err
}
