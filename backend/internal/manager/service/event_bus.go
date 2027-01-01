package service

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

type EventMatchRule struct {
	Path  string `json:"path"`
	Op    string `json:"op"`
	Value string `json:"value,omitempty"`
}

type WorkspaceEventRoute struct {
	ID              string           `json:"id"`
	WorkspaceID     string           `json:"workspace_id"`
	Name            string           `json:"name"`
	SourceKind      string           `json:"source_kind"`
	EventType       string           `json:"event_type"`
	MatchRules      []EventMatchRule `json:"match_rules"`
	TargetAgentID   string           `json:"target_agent_id"`
	TargetAgentName string           `json:"target_agent_name,omitempty"`
	PromptTemplate  string           `json:"prompt_template"`
	HasSecret       bool             `json:"has_secret"`
	Enabled         bool             `json:"enabled"`
	CreatedBy       *string          `json:"created_by,omitempty"`
	CreatedAt       time.Time        `json:"created_at"`
	UpdatedAt       time.Time        `json:"updated_at"`
}

type WorkspaceEventRouteCreate struct {
	Name           string           `json:"name"`
	SourceKind     string           `json:"source_kind"`
	EventType      string           `json:"event_type,omitempty"`
	MatchRules     []EventMatchRule `json:"match_rules,omitempty"`
	TargetAgentID  string           `json:"target_agent_id"`
	PromptTemplate string           `json:"prompt_template,omitempty"`
	Secret         string           `json:"secret,omitempty"`
	Enabled        *bool            `json:"enabled,omitempty"`
}

type WorkspaceEventRoutePatch struct {
	Name           *string           `json:"name,omitempty"`
	SourceKind     *string           `json:"source_kind,omitempty"`
	EventType      *string           `json:"event_type,omitempty"`
	MatchRules     *[]EventMatchRule `json:"match_rules,omitempty"`
	TargetAgentID  *string           `json:"target_agent_id,omitempty"`
	PromptTemplate *string           `json:"prompt_template,omitempty"`
	Secret         *string           `json:"secret,omitempty"`
	ClearSecret    bool              `json:"clear_secret,omitempty"`
	Enabled        *bool             `json:"enabled,omitempty"`
}

type WorkspaceEventDelivery struct {
	ID                  string          `json:"id"`
	WorkspaceID         string          `json:"workspace_id"`
	RouteID             *string         `json:"route_id,omitempty"`
	RouteName           string          `json:"route_name,omitempty"`
	ExternalEventID     string          `json:"external_event_id,omitempty"`
	SourceKind          string          `json:"source_kind"`
	EventType           string          `json:"event_type"`
	Payload             json.RawMessage `json:"payload"`
	Status              string          `json:"status"`
	DispatchedSessionID *string         `json:"dispatched_session_id,omitempty"`
	DispatchedInputID   *string         `json:"dispatched_input_id,omitempty"`
	ErrorMessage        string          `json:"error_message,omitempty"`
	ReceivedAt          time.Time       `json:"received_at"`
}

type IngestWorkspaceEventInput struct {
	SourceKind      string
	EventType       string
	ExternalEventID string
	Payload         json.RawMessage
	RawBody         []byte
	SignatureHeader string
	BearerSecret    string
}

type IngestWorkspaceEventResult struct {
	MatchedCount int                      `json:"matched_count"`
	Deliveries   []WorkspaceEventDelivery `json:"deliveries"`
}

type EventBusStore interface {
	ListEventRoutes(context.Context, string, string) ([]WorkspaceEventRoute, error)
	CreateEventRoute(context.Context, string, string, WorkspaceEventRouteCreate) (WorkspaceEventRoute, error)
	UpdateEventRoute(context.Context, string, string, string, WorkspaceEventRoutePatch) (WorkspaceEventRoute, error)
	DeleteEventRoute(context.Context, string, string, string) error
	ListEventDeliveries(context.Context, string, string, int) ([]WorkspaceEventDelivery, error)
	IngestWorkspaceEvent(context.Context, string, IngestWorkspaceEventInput) (IngestWorkspaceEventResult, error)
}

func validEventSourceKind(kind string) bool {
	return slices.Contains([]string{"webhook", "github", "gitlab", "feishu", "dingtalk", "custom"}, kind)
}

func validateEventMatchRules(rules []EventMatchRule) error {
	if len(rules) > 16 {
		return Fail("invalid_argument", 400, "事件过滤条件不能超过 16 条")
	}
	for i := range rules {
		r := &rules[i]
		r.Path = strings.TrimSpace(r.Path)
		if r.Path == "" || len(r.Path) > 128 || strings.ContainsRune(r.Path, 0) {
			return Fail("invalid_argument", 400, "过滤字段路径无效")
		}
		if !slices.Contains([]string{"eq", "neq", "contains", "prefix", "exists"}, r.Op) {
			return Fail("invalid_argument", 400, "不支持的事件过滤运算符")
		}
		if r.Op != "exists" && len(r.Value) > 512 {
			return Fail("invalid_argument", 400, "过滤匹配值过长")
		}
	}
	return nil
}

// HashEventSecret hashes a route webhook secret for constant-time comparison.
func HashEventSecret(secret string) string {
	if secret == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// VerifyEventSecret checks either a Bearer secret match against secretHash or
// an HMAC-SHA256 signature header ("sha256=<hex>") signed with the secret hash
// or raw secret (when stored directly for HMAC). To avoid storing raw secrets,
// callers may pass `Authorization: Bearer <secret>` (verified against sha256)
// or sign with `HMAC-SHA256(key=sha256(secret), body)`.
func VerifyEventSecret(secretHash, bearer, sigHeader string, rawBody []byte) bool {
	if secretHash == "" {
		return true
	}
	if bearer != "" {
		got := HashEventSecret(bearer)
		if subtle.ConstantTimeCompare([]byte(got), []byte(secretHash)) == 1 {
			return true
		}
	}
	if sig, ok := strings.CutPrefix(strings.TrimSpace(sigHeader), "sha256="); ok && sig != "" {
		mac := hmac.New(sha256.New, []byte(secretHash))
		_, _ = mac.Write(rawBody)
		expected := hex.EncodeToString(mac.Sum(nil))
		if subtle.ConstantTimeCompare([]byte(strings.ToLower(sig)), []byte(expected)) == 1 {
			return true
		}
	}
	return false
}

// ExtractJSONPath resolves a dot-separated path (e.g. "repository.name" or
// "alert.severity") against a decoded JSON map structure.
func ExtractJSONPath(doc any, path string) (any, bool) {
	curr := doc
	for _, part := range strings.Split(path, ".") {
		m, ok := curr.(map[string]any)
		if !ok {
			return nil, false
		}
		next, exists := m[part]
		if !exists {
			return nil, false
		}
		curr = next
	}
	return curr, true
}

func stringifyJSONScalar(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case bool:
		if val {
			return "true"
		}
		return "false"
	case float64:
		return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%f", val), "0"), ".")
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

// MatchEventRoute evaluates source_kind, event_type, and all JSON-path rules.
func MatchEventRoute(route WorkspaceEventRoute, sourceKind, eventType string, payload any) bool {
	if !route.Enabled {
		return false
	}
	if route.SourceKind != "" && route.SourceKind != "custom" && sourceKind != "" && route.SourceKind != sourceKind {
		return false
	}
	if route.EventType != "" && route.EventType != "*" {
		if prefix, ok := strings.CutSuffix(route.EventType, "*"); ok {
			if !strings.HasPrefix(eventType, prefix) {
				return false
			}
		} else if route.EventType != eventType {
			return false
		}
	}
	for _, rule := range route.MatchRules {
		val, found := ExtractJSONPath(payload, rule.Path)
		switch rule.Op {
		case "exists":
			if !found || val == nil {
				return false
			}
		case "eq":
			if !found || stringifyJSONScalar(val) != rule.Value {
				return false
			}
		case "neq":
			if found && stringifyJSONScalar(val) == rule.Value {
				return false
			}
		case "contains":
			if !found || !strings.Contains(stringifyJSONScalar(val), rule.Value) {
				return false
			}
		case "prefix":
			if !found || !strings.HasPrefix(stringifyJSONScalar(val), rule.Value) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func RenderEventPrompt(route WorkspaceEventRoute, sourceKind, eventType string, payload json.RawMessage) string {
	raw := strings.TrimSpace(string(payload))
	if len(raw) > 8192 {
		raw = raw[:8192] + "...(truncated)"
	}
	tpl := strings.TrimSpace(route.PromptTemplate)
	if tpl == "" {
		return fmt.Sprintf("[业务事件触发 · %s · %s]\n事件路由：%s\n载荷：\n```json\n%s\n```", sourceKind, eventType, route.Name, raw)
	}
	out := strings.ReplaceAll(tpl, "{{source_kind}}", sourceKind)
	out = strings.ReplaceAll(out, "{{event_type}}", eventType)
	out = strings.ReplaceAll(out, "{{route_name}}", route.Name)
	out = strings.ReplaceAll(out, "{{payload}}", raw)
	return out
}

func (s *Service) eventBusStore() (EventBusStore, error) {
	store, ok := s.Store.(EventBusStore)
	if !ok {
		return nil, Fail("event_bus_unavailable", 503, "业务事件路由服务不可用")
	}
	return store, nil
}

func (s *Service) ListEventRoutes(ctx context.Context, w, actor string) ([]WorkspaceEventRoute, error) {
	if !ValidID(w) {
		return nil, Fail("invalid_argument", 400, "工作区标识无效")
	}
	store, err := s.eventBusStore()
	if err != nil {
		return nil, err
	}
	return store.ListEventRoutes(ctx, w, actor)
}

func (s *Service) CreateEventRoute(ctx context.Context, w, actor string, in WorkspaceEventRouteCreate) (WorkspaceEventRoute, error) {
	if !ValidID(w) || !ValidID(in.TargetAgentID) {
		return WorkspaceEventRoute{}, Fail("invalid_argument", 400, "工作区或目标员工标识无效")
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 120 {
		return WorkspaceEventRoute{}, Fail("invalid_argument", 400, "事件路由名称不能为空且不超过120字")
	}
	if in.SourceKind == "" {
		in.SourceKind = "custom"
	}
	if !validEventSourceKind(in.SourceKind) {
		return WorkspaceEventRoute{}, Fail("invalid_argument", 400, "不支持的事件来源类型")
	}
	in.EventType = strings.TrimSpace(in.EventType)
	if len(in.EventType) > 120 || utf8.RuneCountInString(in.PromptTemplate) > 4000 {
		return WorkspaceEventRoute{}, Fail("invalid_argument", 400, "事件类型或提示词模板过长")
	}
	if err := validateEventMatchRules(in.MatchRules); err != nil {
		return WorkspaceEventRoute{}, err
	}
	store, err := s.eventBusStore()
	if err != nil {
		return WorkspaceEventRoute{}, err
	}
	return store.CreateEventRoute(ctx, w, actor, in)
}

func (s *Service) UpdateEventRoute(ctx context.Context, w, actor, routeID string, in WorkspaceEventRoutePatch) (WorkspaceEventRoute, error) {
	if !ValidID(w) || !ValidID(routeID) {
		return WorkspaceEventRoute{}, Fail("invalid_argument", 400, "工作区或路由标识无效")
	}
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		if trimmed == "" || utf8.RuneCountInString(trimmed) > 120 {
			return WorkspaceEventRoute{}, Fail("invalid_argument", 400, "事件路由名称无效")
		}
		in.Name = &trimmed
	}
	if in.SourceKind != nil && !validEventSourceKind(*in.SourceKind) {
		return WorkspaceEventRoute{}, Fail("invalid_argument", 400, "不支持的事件来源类型")
	}
	if in.TargetAgentID != nil && !ValidID(*in.TargetAgentID) {
		return WorkspaceEventRoute{}, Fail("invalid_argument", 400, "目标员工标识无效")
	}
	if in.MatchRules != nil {
		if err := validateEventMatchRules(*in.MatchRules); err != nil {
			return WorkspaceEventRoute{}, err
		}
	}
	store, err := s.eventBusStore()
	if err != nil {
		return WorkspaceEventRoute{}, err
	}
	return store.UpdateEventRoute(ctx, w, actor, routeID, in)
}

func (s *Service) DeleteEventRoute(ctx context.Context, w, actor, routeID string) error {
	if !ValidID(w) || !ValidID(routeID) {
		return Fail("invalid_argument", 400, "工作区或路由标识无效")
	}
	store, err := s.eventBusStore()
	if err != nil {
		return err
	}
	return store.DeleteEventRoute(ctx, w, actor, routeID)
}

func (s *Service) ListEventDeliveries(ctx context.Context, w, actor string, limit int) ([]WorkspaceEventDelivery, error) {
	if !ValidID(w) {
		return nil, Fail("invalid_argument", 400, "工作区标识无效")
	}
	if limit <= 0 {
		limit = 30
	}
	if limit > 100 {
		limit = 100
	}
	store, err := s.eventBusStore()
	if err != nil {
		return nil, err
	}
	return store.ListEventDeliveries(ctx, w, actor, limit)
}

func (s *Service) IngestWorkspaceEvent(ctx context.Context, w string, in IngestWorkspaceEventInput) (IngestWorkspaceEventResult, error) {
	if !ValidID(w) {
		return IngestWorkspaceEventResult{}, Fail("invalid_argument", 400, "工作区标识无效")
	}
	in.SourceKind = strings.TrimSpace(in.SourceKind)
	if in.SourceKind == "" {
		in.SourceKind = "custom"
	}
	if !validEventSourceKind(in.SourceKind) {
		return IngestWorkspaceEventResult{}, Fail("invalid_argument", 400, "不支持的事件来源类型")
	}
	in.EventType = strings.TrimSpace(in.EventType)
	if len(in.Payload) == 0 {
		in.Payload = json.RawMessage(`{}`)
	}
	if !json.Valid(in.Payload) {
		return IngestWorkspaceEventResult{}, Fail("invalid_argument", 400, "事件载荷必须为合法 JSON")
	}
	store, err := s.eventBusStore()
	if err != nil {
		return IngestWorkspaceEventResult{}, err
	}
	return store.IngestWorkspaceEvent(ctx, w, in)
}
