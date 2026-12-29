package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type AdminSessionFilter struct {
	AccountID      string
	ConversationID string
	Q              string
	Mode           string
	Source         string
	Status         string
	From           *time.Time
	To             *time.Time
	BeforeID       string
	BeforeTime     *time.Time
	Limit          int
}

type AdminSessionSummary struct {
	ID               string    `json:"id"`
	WorkspaceID      string    `json:"workspace_id"`
	WorkspaceName    string    `json:"workspace_name"`
	AgentID          string    `json:"agent_id"`
	AgentName        string    `json:"agent_name"`
	ConversationID   *string   `json:"conversation_id"`
	TaskID           *string   `json:"task_id"`
	TaskSpaceID      *string   `json:"task_space_id"`
	Mode             string    `json:"mode"`
	Source           string    `json:"source"`
	Title            string    `json:"title"`
	Lifecycle        string    `json:"lifecycle"`
	AccountID        *string   `json:"account_id"`
	AccountName      string    `json:"account_name"`
	AccountContact   string    `json:"account_contact"`
	Harness          string    `json:"harness"`
	ModelName        string    `json:"model_name"`
	TurnCount        int64     `json:"turn_count"`
	InputCount       int64     `json:"input_count"`
	LatestTurnStatus *string   `json:"latest_turn_status"`
	HasError         bool      `json:"has_error"`
	PreviewInput     string    `json:"preview_input"`
	PreviewReply     string    `json:"preview_reply"`
	CreatedAt        time.Time `json:"created_at"`
	LastActivityAt   time.Time `json:"last_activity_at"`
}

type AdminRelatedSession struct {
	ID               string    `json:"id"`
	Mode             string    `json:"mode"`
	TaskID           *string   `json:"task_id"`
	Title            string    `json:"title"`
	Lifecycle        string    `json:"lifecycle"`
	TurnCount        int64     `json:"turn_count"`
	LatestTurnStatus *string   `json:"latest_turn_status"`
	HasError         bool      `json:"has_error"`
	CreatedAt        time.Time `json:"created_at"`
	LastActivityAt   time.Time `json:"last_activity_at"`
}

type AdminSessionTurn struct {
	ID                    string          `json:"id"`
	InputID               string          `json:"input_id"`
	TurnNo                int64           `json:"turn_no,string"`
	Status                string          `json:"status"`
	ResultSummary         *string         `json:"result_summary"`
	Error                 json.RawMessage `json:"error"`
	HasUnknownToolResults bool            `json:"has_unknown_tool_results"`
	StartedAt             time.Time       `json:"started_at"`
	FinishedAt            *time.Time      `json:"finished_at"`
}

type AdminSessionDetail struct {
	Session         AdminSessionSummary   `json:"session"`
	RelatedSessions []AdminRelatedSession `json:"related_sessions"`
	Turns           []AdminSessionTurn    `json:"turns"`
}

type AdminSessionEventsPage struct {
	Items      []json.RawMessage `json:"items"`
	NextCursor *string           `json:"next_cursor"`
}

type adminSessionStore interface {
	AdminSessions(context.Context, string, AdminSessionFilter) ([]AdminSessionSummary, error)
	AdminSessionDetail(context.Context, string, string) (AdminSessionDetail, error)
	AdminSessionEvents(context.Context, string, string, EventFilter) ([]json.RawMessage, int64, error)
}

var (
	adminSessionModes    = []string{"", "chat", "task"}
	adminSessionSources  = []string{"", "web", "web_group", "feishu", "dingtalk", "wecom", "trigger", "debug", "workspace_mcp", "task_space"}
	adminSessionStatuses = []string{"", "running", "completed", "failed", "interrupted", "canceled", "error"}
)

func adminSessionPageLimit(n int) (int, error) {
	if n == 0 {
		return 20, nil
	}
	if n < 1 || n > 100 {
		return 0, Fail("invalid_argument", 400, "分页大小无效")
	}
	return n, nil
}

func adminSessionScope(actor string, f AdminSessionFilter) string {
	var from, to string
	if f.From != nil {
		from = f.From.UTC().Format(time.RFC3339Nano)
	}
	if f.To != nil {
		to = f.To.UTC().Format(time.RFC3339Nano)
	}
	qDigest := fmt.Sprintf("%x", sha256.Sum256([]byte(f.Q)))
	return strings.Join([]string{
		"admin_sessions", actor, f.AccountID, f.ConversationID,
		f.Mode, f.Source, f.Status, from, to, qDigest,
	}, ":")
}

func validateAdminSessionFilter(f *AdminSessionFilter) error {
	f.Q = strings.TrimSpace(f.Q)
	if len([]rune(f.Q)) > 120 {
		return Fail("invalid_argument", 400, "搜索关键字过长")
	}
	if f.AccountID != "" && !ValidID(f.AccountID) {
		return Fail("invalid_argument", 400, "用户 ID 无效")
	}
	if f.ConversationID != "" && !ValidID(f.ConversationID) {
		return Fail("invalid_argument", 400, "对话 ID 无效")
	}
	if !slices.Contains(adminSessionModes, f.Mode) ||
		!slices.Contains(adminSessionSources, f.Source) ||
		!slices.Contains(adminSessionStatuses, f.Status) {
		return Fail("invalid_argument", 400, "筛选参数无效")
	}
	return nil
}

func (s *Service) ListAdminSessions(ctx context.Context, actor, rawCursor string, f AdminSessionFilter) (Page[AdminSessionSummary], error) {
	out := Page[AdminSessionSummary]{Items: []AdminSessionSummary{}}
	if !ValidID(actor) {
		return out, Fail("invalid_argument", 400, "身份标识无效")
	}
	n, err := adminSessionPageLimit(f.Limit)
	if err != nil {
		return out, err
	}
	if err = validateAdminSessionFilter(&f); err != nil {
		return out, err
	}
	store, ok := s.Store.(adminSessionStore)
	if !ok {
		return out, Fail("dependency_unavailable", 503, "会话排查服务不可用")
	}
	scope := adminSessionScope(actor, f)
	if rawCursor != "" {
		v, e := s.decodeCursor(rawCursor, scope)
		if e != nil {
			return out, e
		}
		if v.Kind != "admin_sessions" || !ValidID(v.ID) || v.Time.IsZero() {
			return out, Fail("invalid_cursor", 400, "分页游标无效")
		}
		f.BeforeID = v.ID
		t := v.Time.UTC()
		f.BeforeTime = &t
	}
	f.Limit = n + 1
	items, err := store.AdminSessions(ctx, actor, f)
	if err != nil {
		return out, err
	}
	if len(items) > n {
		items = items[:n]
		last := items[n-1]
		next, e := s.encodeCursor(cursor{Scope: scope, Kind: "admin_sessions", Time: last.LastActivityAt.UTC(), ID: last.ID})
		if e != nil {
			return out, e
		}
		out.NextCursor = &next
	}
	out.Items = items
	return out, nil
}

func (s *Service) GetAdminSession(ctx context.Context, actor, sessionID string) (AdminSessionDetail, error) {
	var out AdminSessionDetail
	if !ValidID(actor) || !ValidID(sessionID) {
		return out, Fail("invalid_argument", 400, "会话 ID 无效")
	}
	store, ok := s.Store.(adminSessionStore)
	if !ok {
		return out, Fail("dependency_unavailable", 503, "会话排查服务不可用")
	}
	return store.AdminSessionDetail(ctx, actor, sessionID)
}

func (s *Service) ListAdminSessionEvents(ctx context.Context, actor, sessionID, turnID, direction, rawCursor string, limit int) (AdminSessionEventsPage, error) {
	out := AdminSessionEventsPage{Items: []json.RawMessage{}}
	if !ValidID(actor) || !ValidID(sessionID) || (turnID != "" && !ValidID(turnID)) {
		return out, Fail("invalid_argument", 400, "会话或轮次标识无效")
	}
	if direction == "" {
		direction = "backward"
	}
	if direction != "backward" && direction != "forward" {
		return out, Fail("invalid_argument", 400, "历史方向无效")
	}
	store, ok := s.Store.(adminSessionStore)
	if !ok {
		return out, Fail("dependency_unavailable", 503, "会话排查服务不可用")
	}
	scope := "admin_session_events:" + actor + ":" + sessionID + ":" + turnID
	if direction == "backward" {
		page, err := s.readEventHistory(scope, rawCursor, limit, func(f EventFilter) ([]json.RawMessage, int64, error) {
			f.Turn = turnID
			return store.AdminSessionEvents(ctx, actor, sessionID, f)
		})
		if err != nil {
			return out, err
		}
		return AdminSessionEventsPage{Items: page.Items, NextCursor: page.NextCursor}, nil
	}
	return s.listAdminSessionEventsForward(ctx, store, actor, sessionID, turnID, scope, rawCursor, limit)
}

func (s *Service) listAdminSessionEventsForward(ctx context.Context, store adminSessionStore, actor, sessionID, turnID, scope, rawCursor string, limit int) (AdminSessionEventsPage, error) {
	out := AdminSessionEventsPage{Items: []json.RawMessage{}}
	n, err := pageLimit(limit)
	if err != nil {
		return out, err
	}
	after, high := int64(0), int64(-1)
	if rawCursor != "" {
		v, e := s.decodeCursor(rawCursor, scope)
		if e != nil {
			return out, e
		}
		if v.Kind != "admin_history_forward" || v.Seq < 0 || v.High < v.Seq {
			return out, Fail("invalid_cursor", 400, "历史游标无效")
		}
		after, high = v.Seq, v.High
	}
	items, high, err := store.AdminSessionEvents(ctx, actor, sessionID, EventFilter{Turn: turnID, After: after, High: high, Limit: n + 1})
	if err != nil {
		return out, err
	}
	if len(items) > n {
		items = items[:n]
		var last struct {
			Seq string `json:"seq"`
		}
		if err = json.Unmarshal(items[n-1], &last); err != nil {
			return out, err
		}
		seq, e := strconv.ParseInt(last.Seq, 10, 64)
		if e != nil {
			return out, e
		}
		next, e := s.encodeCursor(cursor{Scope: scope, Kind: "admin_history_forward", Seq: seq, High: high})
		if e != nil {
			return out, e
		}
		out.NextCursor = &next
	}
	out.Items = items
	return out, nil
}
