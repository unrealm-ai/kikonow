package service

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MemoryKindEpisodic = "episodic"
	MemoryKindOrg      = "org"
	MemoryKindTaskCard = "task_card"
)

type EmployeeMemory struct {
	ID              string          `json:"id"`
	WorkspaceID     string          `json:"workspace_id"`
	AgentID         string          `json:"agent_id"`
	MemoryKind      string          `json:"memory_kind"`
	SubjectKey      string          `json:"subject_key,omitempty"`
	Title           string          `json:"title"`
	Content         string          `json:"content"`
	StructuredFacts json.RawMessage `json:"structured_facts,omitempty"`
	SourceRef       json.RawMessage `json:"source_ref,omitempty"`
	Confidence      float64         `json:"confidence"`
	ValidUntil      *time.Time      `json:"valid_until,omitempty"`
	CreatedBy       *string         `json:"created_by,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type RememberMemoryInput struct {
	MemoryKind      string          `json:"memory_kind"`
	SubjectKey      string          `json:"subject_key,omitempty"`
	Title           string          `json:"title"`
	Content         string          `json:"content"`
	StructuredFacts json.RawMessage `json:"structured_facts,omitempty"`
	SourceRef       json.RawMessage `json:"source_ref,omitempty"`
	Confidence      *float64        `json:"confidence,omitempty"`
	TTLHours        *int            `json:"ttl_hours,omitempty"`
}

type MemorySearchQuery struct {
	Query      string `json:"query,omitempty"`
	MemoryKind string `json:"memory_kind,omitempty"`
	Limit      int    `json:"limit,omitempty"`
}

type TaskMemoryRecord struct {
	TaskID            string    `json:"task_id"`
	Title             string    `json:"title"`
	Edition           int       `json:"edition"`
	State             string    `json:"state"`
	Requirements      string    `json:"requirements,omitempty"`
	Result            string    `json:"result,omitempty"`
	LatestPlanVersion int       `json:"latest_plan_version"`
	PlanSummary       string    `json:"plan_summary,omitempty"`
	ReviewVerdict     string    `json:"review_verdict,omitempty"`
	ReviewSummary     string    `json:"review_summary,omitempty"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type OrgPersonItem struct {
	BindingID         string   `json:"binding_id"`
	Provider          string   `json:"provider"`
	UserID            string   `json:"user_id"`
	DisplayName       string   `json:"display_name"`
	DepartmentIDs     []string `json:"department_ids"`
	DirectManagerID   *string  `json:"direct_manager_id,omitempty"`
	DirectManagerName string   `json:"direct_manager_name,omitempty"`
	Aliases           []string `json:"aliases"`
}

type OrgDepartmentItem struct {
	BindingID    string   `json:"binding_id"`
	Provider     string   `json:"provider"`
	DepartmentID string   `json:"department_id"`
	DisplayName  string   `json:"display_name"`
	ParentID     string   `json:"parent_id,omitempty"`
	LeaderIDs    []string `json:"leader_ids"`
	LeaderNames  []string `json:"leader_names"`
}

type OrgEmployeeItem struct {
	AgentID string `json:"agent_id"`
	Name    string `json:"name"`
	Role    string `json:"role"`
	Enabled bool   `json:"enabled"`
}

type OrgLookupResult struct {
	People      []OrgPersonItem     `json:"people"`
	Departments []OrgDepartmentItem `json:"departments"`
	Employees   []OrgEmployeeItem   `json:"employees"`
}

type EmployeeMemoryStore interface {
	UpsertEmployeeMemory(context.Context, string, string, string, RememberMemoryInput) (EmployeeMemory, error)
	SearchEmployeeMemories(context.Context, string, string, string, MemorySearchQuery) ([]EmployeeMemory, error)
	DeleteEmployeeMemory(context.Context, string, string, string, string) error
	RecallEmployeeTaskMemories(context.Context, string, string, string, string, int) ([]TaskMemoryRecord, error)
	LookupWorkspaceOrg(context.Context, string, string, string, string, int) (OrgLookupResult, error)
}

func validMemoryKind(kind string) bool {
	return kind == MemoryKindEpisodic || kind == MemoryKindOrg || kind == MemoryKindTaskCard
}

func ValidateRememberMemoryInput(in *RememberMemoryInput) error {
	if !validMemoryKind(in.MemoryKind) {
		return Fail("invalid_argument", 400, "记忆类型必须为 episodic、org 或 task_card")
	}
	in.SubjectKey = strings.TrimSpace(in.SubjectKey)
	if utf8.RuneCountInString(in.SubjectKey) > 160 || strings.ContainsRune(in.SubjectKey, 0) {
		return Fail("invalid_argument", 400, "记忆主题键不能超过160字")
	}
	in.Title = strings.TrimSpace(in.Title)
	if in.Title == "" || utf8.RuneCountInString(in.Title) > 200 || strings.ContainsRune(in.Title, 0) {
		return Fail("invalid_argument", 400, "记忆标题不能为空且不超过200字")
	}
	in.Content = strings.TrimSpace(in.Content)
	if in.Content == "" || utf8.RuneCountInString(in.Content) > 8000 || strings.ContainsRune(in.Content, 0) {
		return Fail("invalid_argument", 400, "记忆正文不能为空且不超过8000字")
	}
	if in.Confidence != nil && (*in.Confidence < 0 || *in.Confidence > 1) {
		return Fail("invalid_argument", 400, "置信度必须在 0 到 1 之间")
	}
	if in.TTLHours != nil && (*in.TTLHours < 1 || *in.TTLHours > 24*365*5) {
		return Fail("invalid_argument", 400, "有效时长（小时）无效")
	}
	if len(in.StructuredFacts) == 0 {
		in.StructuredFacts = json.RawMessage(`{}`)
	} else if !json.Valid(in.StructuredFacts) {
		return Fail("invalid_argument", 400, "structured_facts 必须为合法 JSON")
	}
	if len(in.SourceRef) == 0 {
		in.SourceRef = json.RawMessage(`{}`)
	} else if !json.Valid(in.SourceRef) {
		return Fail("invalid_argument", 400, "source_ref 必须为合法 JSON")
	}
	return nil
}

func (s *Service) employeeMemoryStore() (EmployeeMemoryStore, error) {
	store, ok := s.Store.(EmployeeMemoryStore)
	if !ok {
		return nil, Fail("memory_unavailable", 503, "员工长期记忆服务不可用")
	}
	return store, nil
}

func (s *Service) UpsertEmployeeMemory(ctx context.Context, w, actor, agentID string, in RememberMemoryInput) (EmployeeMemory, error) {
	if !ValidID(w) || !ValidID(agentID) {
		return EmployeeMemory{}, Fail("invalid_argument", 400, "工作区或员工标识无效")
	}
	if err := ValidateRememberMemoryInput(&in); err != nil {
		return EmployeeMemory{}, err
	}
	store, err := s.employeeMemoryStore()
	if err != nil {
		return EmployeeMemory{}, err
	}
	return store.UpsertEmployeeMemory(ctx, w, actor, agentID, in)
}

func (s *Service) SearchEmployeeMemories(ctx context.Context, w, actor, agentID string, q MemorySearchQuery) ([]EmployeeMemory, error) {
	if !ValidID(w) || !ValidID(agentID) {
		return nil, Fail("invalid_argument", 400, "工作区或员工标识无效")
	}
	if q.MemoryKind != "" && !validMemoryKind(q.MemoryKind) {
		return nil, Fail("invalid_argument", 400, "记忆类型过滤值无效")
	}
	if q.Limit <= 0 {
		q.Limit = 20
	}
	if q.Limit > 50 {
		q.Limit = 50
	}
	store, err := s.employeeMemoryStore()
	if err != nil {
		return nil, err
	}
	return store.SearchEmployeeMemories(ctx, w, actor, agentID, q)
}

func (s *Service) DeleteEmployeeMemory(ctx context.Context, w, actor, agentID, memoryID string) error {
	if !ValidID(w) || !ValidID(agentID) || !ValidID(memoryID) {
		return Fail("invalid_argument", 400, "工作区、员工或记忆标识无效")
	}
	store, err := s.employeeMemoryStore()
	if err != nil {
		return err
	}
	return store.DeleteEmployeeMemory(ctx, w, actor, agentID, memoryID)
}

func (s *Service) RecallEmployeeTaskMemories(ctx context.Context, w, actor, agentID, query string, limit int) ([]TaskMemoryRecord, error) {
	if !ValidID(w) || !ValidID(agentID) {
		return nil, Fail("invalid_argument", 400, "工作区或员工标识无效")
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 30 {
		limit = 30
	}
	store, err := s.employeeMemoryStore()
	if err != nil {
		return nil, err
	}
	return store.RecallEmployeeTaskMemories(ctx, w, actor, agentID, strings.TrimSpace(query), limit)
}

func (s *Service) LookupWorkspaceOrg(ctx context.Context, w, actor, query, kind string, limit int) (OrgLookupResult, error) {
	if !ValidID(w) {
		return OrgLookupResult{}, Fail("invalid_argument", 400, "工作区标识无效")
	}
	if kind == "" {
		kind = "all"
	}
	switch kind {
	case "all", "people", "departments", "employees":
	default:
		return OrgLookupResult{}, Fail("invalid_argument", 400, "组织查询范围无效")
	}
	if limit <= 0 {
		limit = 15
	}
	if limit > 50 {
		limit = 50
	}
	store, err := s.employeeMemoryStore()
	if err != nil {
		return OrgLookupResult{}, err
	}
	return store.LookupWorkspaceOrg(ctx, w, actor, strings.TrimSpace(query), kind, limit)
}
