package service

import (
	"context"
	"strings"
	"unicode/utf8"
)

type DispatchReviewStepInput struct {
	NodeKey          string             `json:"node_key"`
	TargetEmployeeID string             `json:"target_employee_id"`
	SandboxID        string             `json:"sandbox_id,omitempty"`
	Instructions     string             `json:"instructions"`
	LeaseSkillIDs    []string           `json:"lease_skill_ids,omitempty"`
	LeaseMCPTools    []StepLeaseMCPTool `json:"lease_mcp_tools,omitempty"`
	OriginInputID    string             `json:"origin_input_id,omitempty"`
}

type SubmitReviewVerdictInput struct {
	Verdict string        `json:"verdict"`
	Summary string        `json:"summary"`
	Issues  []ReviewIssue `json:"issues,omitempty"`
}

type StepReviewStore interface {
	DispatchReviewStep(context.Context, string, string, string, DispatchReviewStepInput) (TaskStepRun, error)
	SubmitReviewVerdict(context.Context, string, string, SubmitReviewVerdictInput) (TaskStepRun, error)
}

func (s *Service) stepReviewStore() (StepReviewStore, error) {
	store, ok := s.Store.(StepReviewStore)
	if !ok {
		return nil, Fail("step_review_unavailable", 503, "独立审核步骤服务不可用")
	}
	return store, nil
}

func ValidateDispatchReviewStep(in *DispatchReviewStepInput) error {
	if !validPlanNodeKey.MatchString(in.NodeKey) {
		return Fail("invalid_argument", 400, "审核节点标识无效")
	}
	if !ValidID(in.TargetEmployeeID) {
		return Fail("invalid_argument", 400, "独立 Reviewer 员工标识无效")
	}
	if in.SandboxID != "" && !ValidID(in.SandboxID) {
		return Fail("invalid_argument", 400, "待验收沙箱标识无效")
	}
	in.Instructions = strings.TrimSpace(in.Instructions)
	if in.Instructions == "" || utf8.RuneCountInString(in.Instructions) > 16000 {
		return Fail("invalid_argument", 400, "审核指令不能为空且不超过16000字")
	}
	for _, sid := range in.LeaseSkillIDs {
		if !ValidID(sid) {
			return Fail("invalid_argument", 400, "租借的 Skill 标识无效")
		}
	}
	for _, mp := range in.LeaseMCPTools {
		if !ValidID(mp.PluginID) || len(mp.ToolNames) == 0 || len(mp.ToolNames) > 32 {
			return Fail("invalid_argument", 400, "租借的 MCP 工具声明无效")
		}
	}
	return nil
}

func (s *Service) DispatchReviewStep(ctx context.Context, w, actor, taskID string, in DispatchReviewStepInput) (TaskStepRun, error) {
	if !ValidID(w) || !ValidID(taskID) {
		return TaskStepRun{}, Fail("invalid_argument", 400, "工作区或任务标识无效")
	}
	if err := ValidateDispatchReviewStep(&in); err != nil {
		return TaskStepRun{}, err
	}
	store, err := s.stepReviewStore()
	if err != nil {
		return TaskStepRun{}, err
	}
	return store.DispatchReviewStep(ctx, w, actor, taskID, in)
}

func ValidateSubmitReviewVerdict(in *SubmitReviewVerdictInput) error {
	if in.Verdict != "approved" && in.Verdict != "rejected" {
		return Fail("invalid_argument", 400, "审核结论必须为 approved 或 rejected")
	}
	in.Summary = strings.TrimSpace(in.Summary)
	if in.Summary == "" || utf8.RuneCountInString(in.Summary) > 8000 {
		return Fail("invalid_argument", 400, "审核结论摘要不能为空且不超过8000字")
	}
	if len(in.Issues) > 64 {
		return Fail("invalid_argument", 400, "审核问题条数不能超过 64")
	}
	for i := range in.Issues {
		issue := &in.Issues[i]
		issue.File = strings.TrimSpace(issue.File)
		issue.Comment = strings.TrimSpace(issue.Comment)
		if issue.Comment == "" || utf8.RuneCountInString(issue.Comment) > 1000 {
			return Fail("invalid_argument", 400, "审核问题说明不能为空且不超过1000字")
		}
		if issue.Severity == "" {
			issue.Severity = "major"
		}
		switch issue.Severity {
		case "critical", "major", "minor", "info":
		default:
			return Fail("invalid_argument", 400, "审核问题级别无效")
		}
	}
	return nil
}

func (s *Service) SubmitReviewVerdict(ctx context.Context, w, sessionID string, in SubmitReviewVerdictInput) (TaskStepRun, error) {
	if !ValidID(w) || !ValidID(sessionID) {
		return TaskStepRun{}, Fail("invalid_argument", 400, "工作区或会话标识无效")
	}
	if err := ValidateSubmitReviewVerdict(&in); err != nil {
		return TaskStepRun{}, err
	}
	store, err := s.stepReviewStore()
	if err != nil {
		return TaskStepRun{}, err
	}
	return store.SubmitReviewVerdict(ctx, w, sessionID, in)
}
