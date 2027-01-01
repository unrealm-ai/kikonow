package service

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/unrealm-ai/kikonow/contracts/environment"
)

const (
	PlanNodeSwarmAgent     = "swarm_agent"
	PlanNodeEmployeeReview = "employee_review"
	PlanNodeHumanGate      = "human_gate"
	PlanNodePlannedWave    = "planned_wave"

	PlanEdgeDependsOn    = "depends_on"
	PlanEdgeRejectReturn = "reject_return"

	SessionRoleOrdinary    = "ordinary"
	SessionRoleSwarmWorker = "swarm_worker"
	SessionRoleReviewer    = "reviewer"

	BuiltinProfileRWFull   = "rw_full"
	BuiltinProfileRWNoBash = "rw_no_bash"
	BuiltinProfileRONoBash = "ro_no_bash"
)

var validPlanNodeKey = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type TaskPlanNode struct {
	ID                  string          `json:"id,omitempty"`
	NodeKey             string          `json:"node_key"`
	Title               string          `json:"title"`
	NodeKind            string          `json:"node_kind"`
	WorkerArchetype     string          `json:"worker_archetype,omitempty"`
	TargetEmployeeID    *string         `json:"target_employee_id,omitempty"`
	TargetEmployeeName  string          `json:"target_employee_name,omitempty"`
	Status              string          `json:"status"`
	SandboxPolicy       json.RawMessage `json:"sandbox_policy,omitempty"`
	CapabilityLeaseSpec json.RawMessage `json:"capability_lease_spec,omitempty"`
	Ordinal             int             `json:"ordinal"`
}

type TaskPlanEdge struct {
	FromNodeKey string `json:"from_node_key"`
	ToNodeKey   string `json:"to_node_key"`
	EdgeKind    string `json:"edge_kind"`
}

type TaskPlanDiff struct {
	AddedNodes   []string `json:"added_nodes"`
	RemovedNodes []string `json:"removed_nodes"`
	ChangedNodes []string `json:"changed_nodes"`
	AddedEdges   int      `json:"added_edges"`
	RemovedEdges int      `json:"removed_edges"`
}

type TaskPlanVersion struct {
	ID              string         `json:"id"`
	TaskID          string         `json:"task_id"`
	Edition         int            `json:"edition"`
	PlanVersion     int            `json:"plan_version"`
	ParentVersion   *int           `json:"parent_version,omitempty"`
	ChangeReason    string         `json:"change_reason"`
	Summary         string         `json:"summary"`
	CreatedByTurnID *string        `json:"created_by_turn_id,omitempty"`
	CreatedAt       time.Time      `json:"created_at"`
	Nodes           []TaskPlanNode `json:"nodes"`
	Edges           []TaskPlanEdge `json:"edges"`
	Diff            *TaskPlanDiff  `json:"diff,omitempty"`
}

type ReviewIssue struct {
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Severity string `json:"severity"`
	Comment  string `json:"comment"`
}

type TaskStepRun struct {
	ID                  string        `json:"id"`
	WorkspaceID         string        `json:"workspace_id"`
	TaskID              string        `json:"task_id"`
	Edition             int           `json:"edition"`
	PlanVersion         int           `json:"plan_version"`
	NodeKey             string        `json:"node_key"`
	Attempt             int           `json:"attempt"`
	SessionRole         string        `json:"session_role"`
	WorkerArchetype     string        `json:"worker_archetype,omitempty"`
	AgentID             string        `json:"agent_id"`
	AgentName           string        `json:"agent_name,omitempty"`
	SessionID           *string       `json:"session_id,omitempty"`
	SandboxID           *string       `json:"sandbox_id,omitempty"`
	SandboxAttachmentID *string       `json:"sandbox_attachment_id,omitempty"`
	CapabilityLeaseID   *string       `json:"capability_lease_id,omitempty"`
	BatchID             *string       `json:"batch_id,omitempty"`
	Status              string        `json:"status"`
	OutputSummary       string        `json:"output_summary,omitempty"`
	OutputArtifacts     []string      `json:"output_artifacts"`
	GitBranch           string        `json:"git_branch,omitempty"`
	GitCommit           string        `json:"git_commit,omitempty"`
	BlockerCode         string        `json:"blocker_code,omitempty"`
	BlockerDetail       string        `json:"blocker_detail,omitempty"`
	ReviewVerdict       string        `json:"review_verdict,omitempty"`
	ReviewComments      []ReviewIssue `json:"review_comments"`
	HumanRequestID      *string       `json:"human_request_id,omitempty"`
	StartedAt           time.Time     `json:"started_at"`
	FinishedAt          *time.Time    `json:"finished_at,omitempty"`
}

type TaskPlanDetail struct {
	TaskID         string            `json:"task_id"`
	Edition        int               `json:"edition"`
	AutoWakeCount  int               `json:"auto_wake_count"`
	AutoWakeBudget int               `json:"auto_wake_budget"`
	CurrentVersion *TaskPlanVersion  `json:"current_version,omitempty"`
	Versions       []TaskPlanVersion `json:"versions"`
	StepRuns       []TaskStepRun     `json:"step_runs"`
}

type SaveTaskPlanInput struct {
	BasePlanVersion int            `json:"base_plan_version"`
	ChangeReason    string         `json:"change_reason,omitempty"`
	Summary         string         `json:"summary"`
	CreatedByTurnID string         `json:"created_by_turn_id,omitempty"`
	Nodes           []TaskPlanNode `json:"nodes"`
	Edges           []TaskPlanEdge `json:"edges,omitempty"`
}

type StepLeaseMCPTool struct {
	PluginID  string   `json:"plugin_id"`
	ToolNames []string `json:"tool_names"`
}

type StepSandboxBinding struct {
	Mode            string   `json:"mode,omitempty"`
	SandboxID       string   `json:"sandbox_id,omitempty"`
	TemplateID      string   `json:"template_id,omitempty"`
	IsolationMode   string   `json:"isolation_mode,omitempty"`
	WorktreeRelPath string   `json:"worktree_rel_path,omitempty"`
	WorktreeBranch  string   `json:"worktree_branch,omitempty"`
	WriteScopes     []string `json:"write_scopes,omitempty"`
}

type DispatchStepSpec struct {
	NodeKey        string              `json:"node_key"`
	Archetype      string              `json:"archetype,omitempty"`
	Instructions   string              `json:"instructions"`
	BuiltinProfile string              `json:"builtin_profile,omitempty"`
	LeaseSkillIDs  []string            `json:"lease_skill_ids,omitempty"`
	LeaseMCPTools  []StepLeaseMCPTool  `json:"lease_mcp_tools,omitempty"`
	SandboxBinding *StepSandboxBinding `json:"sandbox_binding,omitempty"`
}

type DispatchStepsInput struct {
	OriginInputID string             `json:"origin_input_id,omitempty"`
	Steps         []DispatchStepSpec `json:"steps"`
}

type StepSubmitOutputInput struct {
	Summary   string   `json:"summary"`
	Artifacts []string `json:"artifacts,omitempty"`
	GitBranch string   `json:"git_branch,omitempty"`
	GitCommit string   `json:"git_commit,omitempty"`
}

type StepReportBlockerInput struct {
	BlockerCode string `json:"blocker_code"`
	Detail      string `json:"detail"`
}

type OrchestratorWakeStepItem struct {
	StepRunID      string        `json:"step_run_id"`
	NodeKey        string        `json:"node_key"`
	Attempt        int           `json:"attempt"`
	SessionRole    string        `json:"session_role"`
	Status         string        `json:"status"`
	OutputSummary  string        `json:"output_summary,omitempty"`
	Artifacts      []string      `json:"artifacts,omitempty"`
	GitBranch      string        `json:"git_branch,omitempty"`
	GitCommit      string        `json:"git_commit,omitempty"`
	BlockerCode    string        `json:"blocker_code,omitempty"`
	BlockerDetail  string        `json:"blocker_detail,omitempty"`
	ReviewVerdict  string        `json:"review_verdict,omitempty"`
	ReviewComments []ReviewIssue `json:"review_comments,omitempty"`
}

type OrchestratorWakePayload struct {
	Kind            string                     `json:"kind"`
	TaskID          string                     `json:"task_id"`
	PlanVersion     int                        `json:"plan_version"`
	BudgetExhausted bool                       `json:"budget_exhausted,omitempty"`
	AutoWakeCount   int                        `json:"auto_wake_count"`
	AutoWakeBudget  int                        `json:"auto_wake_budget"`
	Steps           []OrchestratorWakeStepItem `json:"steps,omitempty"`
	HumanDecision   string                     `json:"human_decision,omitempty"`
	HumanReason     string                     `json:"human_reason,omitempty"`
}

type PlanMCPScope struct {
	WorkspaceID      string
	AgentID          string
	ActorID          string
	SessionID        string
	SessionRole      string
	TurnID           string
	InputID          string
	OrchestratorWake bool
	FocusTaskID      string
	ReportOnly       bool
}

type PlanMCPStore interface {
	TaskPlanStore
	StepReviewStore
	ResourcePoolPolicyStore
	ResolvePlanMCPScope(context.Context, WorkScope) (PlanMCPScope, error)
}

type TaskPlanStore interface {
	GetTaskPlan(context.Context, string, string, string) (TaskPlanDetail, error)
	SaveTaskPlan(context.Context, string, string, string, SaveTaskPlanInput) (TaskPlanVersion, error)
	DispatchSwarmSteps(context.Context, string, string, string, DispatchStepsInput) ([]TaskStepRun, error)
	SubmitStepOutput(context.Context, string, string, StepSubmitOutputInput) (TaskStepRun, error)
	ReportStepBlocker(context.Context, string, string, StepReportBlockerInput) (TaskStepRun, error)
}

func validPlanNodeKind(kind string) bool {
	return kind == PlanNodeSwarmAgent || kind == PlanNodeEmployeeReview || kind == PlanNodeHumanGate || kind == PlanNodePlannedWave
}

func validPlanNodeStatus(status string) bool {
	switch status {
	case "pending", "ready", "running", "passed", "rejected", "blocked", "waiting_human", "skipped", "canceled":
		return true
	default:
		return false
	}
}

func validArchetype(a string) bool {
	switch a {
	case "", "coder", "tester", "checker", "researcher", "deployer", "custom":
		return true
	default:
		return false
	}
}

func validBlockerCode(code string) bool {
	switch code {
	case "missing_permission", "missing_skill", "missing_context", "code_conflict", "test_failed", "env_failure", "need_human":
		return true
	default:
		return false
	}
}

// ValidatePlanDAG verifies node keys, kinds, statuses, edge references, and
// ensures depends_on edges form an acyclic DAG (reject_return back-edges are permitted).
func ValidatePlanDAG(in *SaveTaskPlanInput) error {
	if in.BasePlanVersion < 0 {
		return Fail("invalid_argument", 400, "计划基准版本号无效")
	}
	in.Summary = strings.TrimSpace(in.Summary)
	in.ChangeReason = strings.TrimSpace(in.ChangeReason)
	if in.Summary == "" || utf8.RuneCountInString(in.Summary) > 400 || strings.ContainsRune(in.Summary, 0) {
		return Fail("invalid_argument", 400, "计划摘要不能为空且不超过400字")
	}
	if utf8.RuneCountInString(in.ChangeReason) > 500 || strings.ContainsRune(in.ChangeReason, 0) {
		return Fail("invalid_argument", 400, "改计划原因不能超过500字")
	}
	if len(in.Nodes) == 0 || len(in.Nodes) > 32 {
		return Fail("invalid_argument", 400, "计划节点数量须在 1–32 之间")
	}
	if len(in.Edges) > 96 {
		return Fail("invalid_argument", 400, "计划边数量不能超过 96 条")
	}
	nodeSet, err := validatePlanNodes(in.Nodes)
	if err != nil {
		return err
	}
	return validatePlanEdgesAcyclic(in.Nodes, in.Edges, nodeSet)
}

func validatePlanNodes(nodes []TaskPlanNode) (map[string]bool, error) {
	nodeSet := make(map[string]bool, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		n.Title = strings.TrimSpace(n.Title)
		n.WorkerArchetype = strings.TrimSpace(n.WorkerArchetype)
		if !validPlanNodeKey.MatchString(n.NodeKey) || nodeSet[n.NodeKey] {
			return nil, Fail("invalid_argument", 400, "节点标识无效或重复")
		}
		nodeSet[n.NodeKey] = true
		if n.Title == "" || utf8.RuneCountInString(n.Title) > 120 || strings.ContainsRune(n.Title, 0) {
			return nil, Fail("invalid_argument", 400, "节点标题不能为空且不超过120字")
		}
		if !validPlanNodeKind(n.NodeKind) {
			return nil, Fail("invalid_argument", 400, "不支持的计划节点类型")
		}
		if !validArchetype(n.WorkerArchetype) {
			return nil, Fail("invalid_argument", 400, "不支持的 Worker 角色类型")
		}
		if n.TargetEmployeeID != nil && *n.TargetEmployeeID != "" && !ValidID(*n.TargetEmployeeID) {
			return nil, Fail("invalid_argument", 400, "目标审核员工标识无效")
		}
		if n.Status == "" {
			n.Status = "pending"
		}
		if !validPlanNodeStatus(n.Status) {
			return nil, Fail("invalid_argument", 400, "计划节点状态无效")
		}
		n.Ordinal = i
	}
	return nodeSet, nil
}

func validatePlanEdgesAcyclic(nodes []TaskPlanNode, edges []TaskPlanEdge, nodeSet map[string]bool) error {
	inDegree := make(map[string]int, len(nodes))
	adj := make(map[string][]string, len(nodes))
	seenEdges := make(map[string]bool, len(edges))
	for _, e := range edges {
		if !nodeSet[e.FromNodeKey] || !nodeSet[e.ToNodeKey] || e.FromNodeKey == e.ToNodeKey {
			return Fail("invalid_argument", 400, "计划边引用了不存在或自环的节点")
		}
		if e.EdgeKind != PlanEdgeDependsOn && e.EdgeKind != PlanEdgeRejectReturn {
			return Fail("invalid_argument", 400, "不支持的计划边类型")
		}
		key := e.FromNodeKey + ":" + e.ToNodeKey + ":" + e.EdgeKind
		if seenEdges[key] {
			continue
		}
		seenEdges[key] = true
		if e.EdgeKind == PlanEdgeDependsOn {
			adj[e.FromNodeKey] = append(adj[e.FromNodeKey], e.ToNodeKey)
			inDegree[e.ToNodeKey]++
		}
	}
	queue := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if inDegree[n.NodeKey] == 0 {
			queue = append(queue, n.NodeKey)
		}
	}
	visited := 0
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		visited++
		for _, next := range adj[curr] {
			inDegree[next]--
			if inDegree[next] == 0 {
				queue = append(queue, next)
			}
		}
	}
	if visited != len(nodes) {
		return Fail("plan_dag_cycle", 400, "计划依赖边存在循环，请修正为无环 DAG")
	}
	return nil
}

// ComputePlanDiff summarizes node and edge changes between consecutive plan versions.
func ComputePlanDiff(prev, curr TaskPlanVersion) *TaskPlanDiff {
	prevNodes := make(map[string]TaskPlanNode, len(prev.Nodes))
	for _, n := range prev.Nodes {
		prevNodes[n.NodeKey] = n
	}
	currNodes := make(map[string]TaskPlanNode, len(curr.Nodes))
	diff := &TaskPlanDiff{AddedNodes: []string{}, RemovedNodes: []string{}, ChangedNodes: []string{}}
	for _, n := range curr.Nodes {
		currNodes[n.NodeKey] = n
		old, ok := prevNodes[n.NodeKey]
		if !ok {
			diff.AddedNodes = append(diff.AddedNodes, n.NodeKey)
		} else if old.Title != n.Title || old.NodeKind != n.NodeKind || old.Status != n.Status || old.WorkerArchetype != n.WorkerArchetype {
			diff.ChangedNodes = append(diff.ChangedNodes, n.NodeKey)
		}
	}
	for _, n := range prev.Nodes {
		if _, ok := currNodes[n.NodeKey]; !ok {
			diff.RemovedNodes = append(diff.RemovedNodes, n.NodeKey)
		}
	}
	prevEdges := make(map[string]bool, len(prev.Edges))
	for _, e := range prev.Edges {
		prevEdges[e.FromNodeKey+":"+e.ToNodeKey+":"+e.EdgeKind] = true
	}
	currEdges := make(map[string]bool, len(curr.Edges))
	for _, e := range curr.Edges {
		k := e.FromNodeKey + ":" + e.ToNodeKey + ":" + e.EdgeKind
		currEdges[k] = true
		if !prevEdges[k] {
			diff.AddedEdges++
		}
	}
	for k := range prevEdges {
		if !currEdges[k] {
			diff.RemovedEdges++
		}
	}
	return diff
}

func (s *Service) taskPlanStore() (TaskPlanStore, error) {
	store, ok := s.Store.(TaskPlanStore)
	if !ok {
		return nil, Fail("task_plan_unavailable", 503, "任务计划编排服务不可用")
	}
	return store, nil
}

func (s *Service) GetTaskPlan(ctx context.Context, w, actor, taskID string) (TaskPlanDetail, error) {
	if !ValidID(w) || !ValidID(taskID) {
		return TaskPlanDetail{}, Fail("invalid_argument", 400, "工作区或任务标识无效")
	}
	store, err := s.taskPlanStore()
	if err != nil {
		return TaskPlanDetail{}, err
	}
	return store.GetTaskPlan(ctx, w, actor, taskID)
}

func (s *Service) SaveTaskPlan(ctx context.Context, w, actor, taskID string, in SaveTaskPlanInput) (TaskPlanVersion, error) {
	if !ValidID(w) || !ValidID(taskID) {
		return TaskPlanVersion{}, Fail("invalid_argument", 400, "工作区或任务标识无效")
	}
	if err := ValidatePlanDAG(&in); err != nil {
		return TaskPlanVersion{}, err
	}
	store, err := s.taskPlanStore()
	if err != nil {
		return TaskPlanVersion{}, err
	}
	return store.SaveTaskPlan(ctx, w, actor, taskID, in)
}

func ValidateDispatchSteps(in *DispatchStepsInput) error {
	if len(in.Steps) == 0 || len(in.Steps) > 8 {
		return Fail("invalid_argument", 400, "单次派发步骤数量须在 1–8 之间")
	}
	seenNodes := make(map[string]bool, len(in.Steps))
	for i := range in.Steps {
		step := &in.Steps[i]
		if !validPlanNodeKey.MatchString(step.NodeKey) || seenNodes[step.NodeKey] {
			return Fail("invalid_argument", 400, "派发步骤的节点标识无效或重复")
		}
		seenNodes[step.NodeKey] = true
		step.Instructions = strings.TrimSpace(step.Instructions)
		if step.Instructions == "" || utf8.RuneCountInString(step.Instructions) > 16000 {
			return Fail("invalid_argument", 400, "步骤指令不能为空且不超过16000字")
		}
		if step.Archetype == "" {
			step.Archetype = "custom"
		}
		if !validArchetype(step.Archetype) {
			return Fail("invalid_argument", 400, "不支持的 Worker 角色")
		}
		if step.BuiltinProfile == "" {
			step.BuiltinProfile = BuiltinProfileRWFull
		}
		if !slices.Contains([]string{BuiltinProfileRWFull, BuiltinProfileRWNoBash, BuiltinProfileRONoBash}, step.BuiltinProfile) {
			return Fail("invalid_argument", 400, "不支持的沙箱工具权限档位")
		}
		for _, sid := range step.LeaseSkillIDs {
			if !ValidID(sid) {
				return Fail("invalid_argument", 400, "租借的 Skill 标识无效")
			}
		}
		for _, mp := range step.LeaseMCPTools {
			if !ValidID(mp.PluginID) || len(mp.ToolNames) == 0 || len(mp.ToolNames) > 32 {
				return Fail("invalid_argument", 400, "租借的 MCP 工具声明无效")
			}
		}
		if step.SandboxBinding != nil {
			if err := validateStepSandboxBinding(step.SandboxBinding, step.BuiltinProfile); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateStepSandboxBinding(b *StepSandboxBinding, builtinProfile string) error {
	if b.Mode == "" {
		b.Mode = environment.LifecyclePersistent
	}
	if b.Mode != environment.LifecyclePersistent && b.Mode != environment.LifecycleEphemeral {
		return Fail("invalid_argument", 400, "沙箱模式必须为 persistent 或 ephemeral")
	}
	if b.Mode == environment.LifecyclePersistent && b.SandboxID != "" && !ValidID(b.SandboxID) {
		return Fail("invalid_argument", 400, "持久沙箱标识无效")
	}
	if b.TemplateID != "" && !ValidID(b.TemplateID) {
		return Fail("invalid_argument", 400, "沙箱模板标识无效")
	}
	if b.IsolationMode == "" {
		b.IsolationMode = environment.IsolationShared
	}
	if b.IsolationMode != environment.IsolationShared && b.IsolationMode != environment.IsolationGitWorktree && b.IsolationMode != environment.IsolationDirLock {
		return Fail("invalid_argument", 400, "沙箱隔离模式无效")
	}
	if builtinProfile == BuiltinProfileRONoBash && (b.IsolationMode != environment.IsolationShared || len(b.WriteScopes) > 0) {
		return Fail("invalid_argument", 400, "只读步骤不可声明写隔离范围")
	}
	if b.IsolationMode == environment.IsolationDirLock {
		cleaned := make([]string, 0, len(b.WriteScopes))
		for _, raw := range b.WriteScopes {
			norm, ok := NormalizeWriteScope(raw)
			if !ok {
				return Fail("invalid_argument", 400, "写路径范围格式无效")
			}
			cleaned = append(cleaned, norm)
		}
		if len(cleaned) == 0 {
			return Fail("invalid_argument", 400, "目录锁模式至少需要一个写路径范围")
		}
		b.WriteScopes = cleaned
	}
	return nil
}

func (s *Service) DispatchSwarmSteps(ctx context.Context, w, actor, taskID string, in DispatchStepsInput) ([]TaskStepRun, error) {
	if !ValidID(w) || !ValidID(taskID) {
		return nil, Fail("invalid_argument", 400, "工作区或任务标识无效")
	}
	if err := ValidateDispatchSteps(&in); err != nil {
		return nil, err
	}
	store, err := s.taskPlanStore()
	if err != nil {
		return nil, err
	}
	return store.DispatchSwarmSteps(ctx, w, actor, taskID, in)
}

func ValidateSubmitStepOutput(in *StepSubmitOutputInput) error {
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Summary == "" || utf8.RuneCountInString(in.Summary) > 8000 {
		return Fail("invalid_argument", 400, "步骤成果摘要不能为空且不超过8000字")
	}
	if len(in.Artifacts) > 32 {
		return Fail("invalid_argument", 400, "产物路径数量不能超过 32")
	}
	return nil
}

func (s *Service) SubmitStepOutput(ctx context.Context, w, sessionID string, in StepSubmitOutputInput) (TaskStepRun, error) {
	if !ValidID(w) || !ValidID(sessionID) {
		return TaskStepRun{}, Fail("invalid_argument", 400, "工作区或会话标识无效")
	}
	if err := ValidateSubmitStepOutput(&in); err != nil {
		return TaskStepRun{}, err
	}
	store, err := s.taskPlanStore()
	if err != nil {
		return TaskStepRun{}, err
	}
	return store.SubmitStepOutput(ctx, w, sessionID, in)
}

func ValidateReportStepBlocker(in *StepReportBlockerInput) error {
	in.Detail = strings.TrimSpace(in.Detail)
	if !validBlockerCode(in.BlockerCode) || in.Detail == "" || utf8.RuneCountInString(in.Detail) > 4000 {
		return Fail("invalid_argument", 400, "卡点编码或详情无效")
	}
	return nil
}

func (s *Service) ReportStepBlocker(ctx context.Context, w, sessionID string, in StepReportBlockerInput) (TaskStepRun, error) {
	if !ValidID(w) || !ValidID(sessionID) {
		return TaskStepRun{}, Fail("invalid_argument", 400, "工作区或会话标识无效")
	}
	if err := ValidateReportStepBlocker(&in); err != nil {
		return TaskStepRun{}, err
	}
	store, err := s.taskPlanStore()
	if err != nil {
		return TaskStepRun{}, err
	}
	return store.ReportStepBlocker(ctx, w, sessionID, in)
}
