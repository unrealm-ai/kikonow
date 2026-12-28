package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	platform "github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

// Tasks are read projections of existing Task/Session facts. All commands still
// enter the Session use cases; this projection owns no execution state.
type Task struct {
	AdminCardRead         bool                  `json:"-"`
	CardFactsOnly         bool                  `json:"card_facts_only,omitempty"`
	Card                  *TaskCard             `json:"card,omitempty"`
	Inline                bool                  `json:"inline,omitempty"`
	VideoGenerationStatus *string               `json:"video_generation_status,omitempty"`
	ReportedProgress      *ReportedProgress     `json:"reported_progress"`
	WorkItemID            *string               `json:"work_item_id,omitempty"`
	PlanningState         string                `json:"planning_state"`
	PlanningVersion       int64                 `json:"planning_version,string"`
	TaskSpaceID           *string               `json:"task_space_id,omitempty"`
	ProjectID             *string               `json:"project_id,omitempty"`
	Project               *platform.ProjectRef  `json:"project,omitempty"`
	TaskID                string                `json:"task_id"`
	SessionID             string                `json:"session_id"`
	ConversationID        string                `json:"conversation_id,omitempty"`
	Title                 *string               `json:"title"`
	Agent                 TaskAgent             `json:"agent"`
	Source                TaskSource            `json:"source"`
	Lifecycle             string                `json:"lifecycle"`
	Execution             Execution             `json:"execution"`
	LatestInput           *TaskInputSummary     `json:"latest_input"`
	LatestTurn            *TaskTurnSummary      `json:"latest_turn"`
	CreatedAt             time.Time             `json:"created_at"`
	Revision              int64                 `json:"revision,string"`
	AcceptsInput          bool                  `json:"accepts_input"`
	InputBlockReason      *string               `json:"input_block_reason"`
	Actions               map[string]TaskAction `json:"actions"`
}
type TaskInputSummary struct {
	ID           string  `json:"id"`
	Status       string  `json:"status"`
	DeliveryMode string  `json:"delivery_mode"`
	TurnID       *string `json:"turn_id"`
}
type TaskTurnSummary struct {
	ID                    string     `json:"id"`
	TurnNo                int64      `json:"turn_no,string"`
	Status                string     `json:"status"`
	StartedAt             time.Time  `json:"started_at"`
	FinishedAt            *time.Time `json:"finished_at"`
	HasUnknownToolResults bool       `json:"has_unknown_tool_results"`
}
type TaskAgent struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}
type TaskSource struct {
	Kind          string  `json:"kind"`
	ChatSessionID *string `json:"chat_session_id"`
	ChatInputID   *string `json:"chat_input_id"`
}
type TaskAction struct {
	Allowed bool    `json:"allowed"`
	Reason  *string `json:"reason"`
}
type TaskImage struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type TaskDetail struct {
	Task
	Videos           []TaskImage          `json:"videos,omitempty"`
	VideoGenerations []TaskVideoStatus    `json:"video_generations,omitempty"`
	Images           []TaskImage          `json:"images,omitempty"`
	Progress         *TaskProgress        `json:"progress,omitempty"`
	Artifacts        []TaskDetailArtifact `json:"artifacts,omitempty"`
	InitialInput     *Input               `json:"initial_input"`
	LatestResult     *TaskResultPreview   `json:"latest_result"`
}
type TaskVideoStatus struct {
	ID      string `json:"generation_id"`
	Status  string `json:"status"`
	Seconds int    `json:"seconds"`
}
type TaskResultPreview struct {
	TurnID    string `json:"turn_id"`
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}
type TaskFilter struct {
	Relation, BusinessState                                                       string
	WorkItem                                                                      string
	IncludeCounts, CardsOnly                                                      bool
	TaskSpace, Project                                                            string
	Q, Agent, Conversation, ExecutionState, LatestTurnStatus, Lifecycle, BeforeID string
	BeforeTime                                                                    time.Time
	Limit                                                                         int
}

// SupplementReceipt identifies a user supplement that joined this Turn.
// Native context evidence does not establish semantic application.
type SupplementReceipt struct {
	InputID      string  `json:"input_id"`
	InputSeq     int64   `json:"input_seq,string"`
	ContextState *string `json:"context_state"`
}

type TurnSupplements struct {
	Receipts  []SupplementReceipt `json:"supplement_receipts"`
	Truncated bool                `json:"supplement_receipts_truncated"`
}

type TaskReportEntry struct {
	TurnSupplements
	ReportID       *string         `json:"report_id"`
	SourceInputID  string          `json:"source_input_id"`
	SourceInputSeq int64           `json:"source_input_seq,string"`
	SourceTurnID   *string         `json:"source_turn_id"`
	Outcome        string          `json:"outcome"`
	Status         string          `json:"status"`
	Reason         *string         `json:"reason"`
	Target         json.RawMessage `json:"target"`
	CreatedAt      *time.Time      `json:"created_at"`
}
type ReportFilter struct {
	Turn, Input string
	Before      int64
	Limit       int
}
type TaskStore interface {
	TaskCounts(context.Context, string, string, TaskFilter) (map[string]int, error)
	Tasks(context.Context, string, string, TaskFilter) ([]Task, error)
	Task(context.Context, string, string, string) (TaskDetail, error)
	TaskReports(context.Context, string, string, string, ReportFilter) ([]TaskReportEntry, error)
}

type TaskArtifactStore interface {
	TaskArtifactDownload(ctx context.Context, workspace, actor, taskID, artifactID string) (Artifact, []byte, error)
}

type CreateProjectTask struct {
	Title           string `json:"title"`
	Goal            string `json:"goal"`
	AgentID         string `json:"agent_id"`
	NeedsAcceptance bool   `json:"needs_acceptance,omitempty"`
}

type ProjectTaskStore interface {
	CreateProjectTask(ctx context.Context, workspace, actor, projectID, key, fingerprint string, req CreateProjectTask) (Task, bool, error)
}

func (s *Service) CreateProjectTask(ctx context.Context, workspace, actor, projectID, key string, req CreateProjectTask) (Task, bool, error) {
	if !ValidID(projectID) || !ValidID(req.AgentID) {
		return Task{}, false, Fail("invalid_request", 400, "项目或 AI 员工标识无效")
	}
	if !validKey(key) {
		return Task{}, false, Fail("invalid_request", 400, "请提供有效的 Idempotency-Key")
	}
	req.Title = strings.TrimSpace(req.Title)
	req.Goal = strings.TrimSpace(req.Goal)
	if !workText(req.Title, 200) || !workText(req.Goal, 4000) || strings.ContainsRune(req.Title+req.Goal, '\x00') {
		return Task{}, false, Fail("invalid_request", 400, "任务标题或目标无效")
	}
	store, ok := s.Store.(ProjectTaskStore)
	if !ok {
		return Task{}, false, Fail("dependency_unavailable", 503, "项目任务创建尚未接入")
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return Task{}, false, err
	}
	sum := sha256.Sum256(raw)
	task, replayed, err := store.CreateProjectTask(ctx, workspace, actor, projectID, key, hex.EncodeToString(sum[:]), req)
	if err == nil {
		task.projectCardSteps()
	}
	return task, replayed, err
}

func taskLimit(n int) (int, error) {
	if n == 0 {
		return 20, nil
	}
	if n < 1 || n > 100 {
		return 0, Fail("invalid_argument", 400, "分页大小须为 1–100")
	}
	return n, nil
}
func (s *Service) ListTasks(ctx context.Context, w, actor, raw string, f TaskFilter) (Page[Task], error) {
	out := Page[Task]{Items: []Task{}}
	n, err := taskLimit(f.Limit)
	if err != nil {
		return out, err
	}
	f.Q = strings.TrimSpace(f.Q)
	if (!f.CardsOnly && (f.Relation != "" || f.BusinessState != "")) || !slices.Contains([]string{"", "created", "following"}, f.Relation) || !slices.Contains([]string{"", "planned", "working", "review", "confirmation", "stopping", "blocked", "completed", "canceled"}, f.BusinessState) {
		return out, Fail("invalid_argument", 400, "任务卡关系或业务状态无效")
	}
	if f.WorkItem != "" && !ValidID(f.WorkItem) || f.TaskSpace != "" && !ValidID(f.TaskSpace) || f.Project != "" && !ValidID(f.Project) || utf8.RuneCountInString(f.Q) > 200 || (f.Agent != "" && !ValidID(f.Agent)) || (f.Conversation != "" && !ValidID(f.Conversation)) || !slices.Contains([]string{"", "idle", "queued", "running", "stopping", "blocked"}, f.ExecutionState) || !slices.Contains([]string{"", "running", "stopping", "completed", "failed", "canceled", "interrupted"}, f.LatestTurnStatus) || !slices.Contains([]string{"", "active", "archived"}, f.Lifecycle) {
		return out, Fail("invalid_argument", 400, "任务筛选参数无效")
	}
	parts := []string{w, actor, f.Q, f.Agent, f.Conversation, f.ExecutionState, f.LatestTurnStatus, f.Lifecycle, f.TaskSpace}
	if f.Project != "" {
		parts = append(parts, "project", f.Project)
	}
	if f.WorkItem != "" {
		parts = append(parts, f.WorkItem)
	}
	if f.CardsOnly {
		parts = append(parts, "cards-only", f.Relation, f.BusinessState)
	}
	encoded, err := json.Marshal(parts)
	if err != nil {
		return out, err
	}
	scope := "tasks:" + string(encoded)
	if raw != "" {
		c, e := s.decodeCursor(raw, scope)
		if e != nil {
			return out, e
		}
		if !ValidID(c.ID) || c.Time.IsZero() {
			return out, Fail("invalid_cursor", 400, "分页游标无效")
		}
		f.BeforeID = c.ID
		f.BeforeTime = c.Time
	}
	f.Limit = n + 1
	items, err := s.Store.Tasks(ctx, w, actor, f)
	if err != nil {
		return out, err
	}
	if len(items) > n {
		items = items[:n]
		last := items[n-1]
		next, e := s.encodeCursor(cursor{Scope: scope, ID: last.TaskID, Time: last.CreatedAt})
		if e != nil {
			return out, e
		}
		out.NextCursor = &next
	}
	for i := range items {
		items[i].projectCardSteps()
	}
	out.Items = items
	if f.IncludeCounts {
		out.StatusCounts, err = s.Store.TaskCounts(ctx, w, actor, f)
	}
	return out, err
}
func (s *Service) GetTask(ctx context.Context, w, actor, id string) (TaskDetail, error) {
	if !ValidID(id) {
		return TaskDetail{}, Fail("resource_not_found", 404, "任务不存在")
	}
	v, err := s.Store.Task(ctx, w, actor, id)
	if err == nil {
		v.projectCardSteps()
	}
	return v, err
}

// projectCardSteps derives the user-facing plan from the current card edition.
// The stored plan and the model's progress receipts retain the reported states.
func (v *Task) projectCardSteps() {
	card := v.Card
	if card == nil || card.Progress == nil || (card.State != "delivered" && card.State != "stopped") {
		return
	}
	progress := *card.Progress
	progress.Steps = slices.Clone(progress.Steps)
	for i := range progress.Steps {
		switch progress.Steps[i].Status {
		case "pending", "in_progress":
			progress.Steps[i].Status = "finished"
		}
	}
	display := *card
	display.Progress = &progress
	v.Card = &display
	v.ReportedProgress = &progress
}

func (s *Service) TaskArtifact(ctx context.Context, w, actor, taskID, artifactID string) (Artifact, []byte, error) {
	if !ValidID(taskID) || !ValidID(artifactID) {
		return Artifact{}, nil, Fail("resource_not_found", 404, "产物不存在")
	}
	store, ok := s.Store.(TaskArtifactStore)
	if !ok {
		return Artifact{}, nil, Fail("artifacts_unavailable", 503, "产物暂不可读")
	}
	return store.TaskArtifactDownload(ctx, w, actor, taskID, artifactID)
}
func (s *Service) ListTaskReports(ctx context.Context, w, actor, id, raw string, f ReportFilter) (Page[TaskReportEntry], error) {
	out := Page[TaskReportEntry]{Items: []TaskReportEntry{}}
	if !ValidID(id) {
		return out, Fail("resource_not_found", 404, "任务不存在")
	}
	if (f.Turn != "" && !ValidID(f.Turn)) || (f.Input != "" && !ValidID(f.Input)) || (f.Turn != "" && f.Input != "") {
		return out, Fail("invalid_argument", 400, "轮次与输入筛选无效")
	}
	n, err := taskLimit(f.Limit)
	if err != nil {
		return out, err
	}
	scope := "task-reports:" + w + ":" + actor + ":" + id + ":" + f.Turn + ":" + f.Input
	if raw != "" {
		c, e := s.decodeCursor(raw, scope)
		if e != nil {
			return out, e
		}
		if c.Kind != "sequence" || c.Seq < 1 {
			return out, Fail("invalid_cursor", 400, "回报游标无效")
		}
		f.Before = c.Seq
	}
	f.Limit = n + 1
	items, err := s.Store.TaskReports(ctx, w, actor, id, f)
	if err != nil {
		return out, err
	}
	if len(items) > n {
		items = items[:n]
		next, e := s.encodeCursor(cursor{Scope: scope, Kind: "sequence", Seq: items[n-1].SourceInputSeq})
		if e != nil {
			return out, e
		}
		out.NextCursor = &next
	}
	out.Items = items
	return out, nil
}
