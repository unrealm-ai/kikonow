package workitems

import (
	"context"
	"errors"
	"net/http"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func registerPlanDAGServers(mux *http.ServeMux, rawStore service.WorkToolStore, secret string) error {
	store, ok := rawStore.(service.PlanMCPStore)
	if !ok {
		return nil
	}
	planSrv, err := buildPlanOrchestratorServer(store)
	if err != nil {
		return err
	}
	workerSrv, err := buildStepWorkerServer(store)
	if err != nil {
		return err
	}
	reviewerSrv, err := buildReviewerServer(store)
	if err != nil {
		return err
	}
	mux.Handle("/mcp/work-items/plan-dag", scopedHandler(planSrv, secret, "mcp-plan-dag", service.WorkInputHeader))
	mux.Handle("/mcp/work-items/step-worker", scopedHandler(workerSrv, secret, "mcp-step-worker", service.WorkInputHeader))
	mux.Handle("/mcp/work-items/reviewer", scopedHandler(reviewerSrv, secret, "mcp-reviewer", service.WorkInputHeader))
	return registerMemoryServer(mux, rawStore, secret)
}

func mcpErrorResult(err error) (*sdk.CallToolResult, any, error) {
	code, message := "dependency_unavailable", "任务编排服务暂不可用"
	var failure *service.Error
	if errors.As(err, &failure) {
		code, message = failure.Code, failure.Message
	}
	return &sdk.CallToolResult{IsError: true}, map[string]any{"error": map[string]string{"code": code, "message": message}}, nil
}

func enforcePlanWriteScope(resolved service.PlanMCPScope, taskID string) error {
	if resolved.ReportOnly {
		return service.Fail("user_authorization_required", 403, "自动推进次数已达上限或当前为汇报轮，请先向用户汇报并等待人工回复")
	}
	if resolved.OrchestratorWake && resolved.FocusTaskID != "" && taskID != resolved.FocusTaskID {
		return service.Fail("orchestrator_scope_violation", 403, "编排态唤醒仅允许操作当前焦点任务卡")
	}
	return nil
}

func buildPlanOrchestratorServer(store service.PlanMCPStore) (*sdk.Server, error) {
	server := sdk.NewServer(&sdk.Implementation{Name: "plan_dag", Version: "1.0.0"}, nil)

	saveSpec, err := loadCardTool("task_card_save_plan", true)
	if err != nil {
		return nil, err
	}
	type savePlanArgs struct {
		TaskID string `json:"task_id"`
		service.SaveTaskPlanInput
	}
	sdk.AddTool(server, saveSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args savePlanArgs) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		if err = enforcePlanWriteScope(resolved, args.TaskID); err != nil {
			return mcpErrorResult(err)
		}
		in := args.SaveTaskPlanInput
		in.CreatedByTurnID = resolved.TurnID
		if !service.ValidID(args.TaskID) {
			return mcpErrorResult(service.Fail("invalid_argument", 400, "任务卡标识无效"))
		}
		if err = service.ValidatePlanDAG(&in); err != nil {
			return mcpErrorResult(err)
		}
		out, err := store.SaveTaskPlan(ctx, resolved.WorkspaceID, "", args.TaskID, in)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, out, nil
	})

	dispatchSpec, err := loadCardTool("task_card_dispatch_step", true)
	if err != nil {
		return nil, err
	}
	type dispatchArgs struct {
		TaskID string                     `json:"task_id"`
		Steps  []service.DispatchStepSpec `json:"steps"`
	}
	sdk.AddTool(server, dispatchSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args dispatchArgs) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		if err = enforcePlanWriteScope(resolved, args.TaskID); err != nil {
			return mcpErrorResult(err)
		}
		if !service.ValidID(args.TaskID) {
			return mcpErrorResult(service.Fail("invalid_argument", 400, "任务卡标识无效"))
		}
		in := service.DispatchStepsInput{OriginInputID: resolved.InputID, Steps: args.Steps}
		if err = service.ValidateDispatchSteps(&in); err != nil {
			return mcpErrorResult(err)
		}
		runs, err := store.DispatchSwarmSteps(ctx, resolved.WorkspaceID, "", args.TaskID, in)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, map[string]any{"items": runs}, nil
	})

	reviewSpec, err := loadCardTool("task_card_dispatch_review_step", true)
	if err != nil {
		return nil, err
	}
	type reviewArgs struct {
		TaskID string `json:"task_id"`
		service.DispatchReviewStepInput
	}
	sdk.AddTool(server, reviewSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args reviewArgs) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		if err = enforcePlanWriteScope(resolved, args.TaskID); err != nil {
			return mcpErrorResult(err)
		}
		if !service.ValidID(args.TaskID) {
			return mcpErrorResult(service.Fail("invalid_argument", 400, "任务卡标识无效"))
		}
		in := args.DispatchReviewStepInput
		in.OriginInputID = resolved.InputID
		if err = service.ValidateDispatchReviewStep(&in); err != nil {
			return mcpErrorResult(err)
		}
		out, err := store.DispatchReviewStep(ctx, resolved.WorkspaceID, "", args.TaskID, in)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, out, nil
	})

	poolSpec, err := loadCardTool("workspace_list_pool_capabilities", true)
	if err != nil {
		return nil, err
	}
	type poolArgs struct {
		AgentID string `json:"agent_id,omitempty"`
	}
	sdk.AddTool(server, poolSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args poolArgs) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		agentID := args.AgentID
		if agentID == "" {
			agentID = resolved.AgentID
		}
		out, err := store.ListEmployeePoolCapabilities(ctx, resolved.WorkspaceID, "", agentID)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, out, nil
	})

	return server, nil
}

func buildStepWorkerServer(store service.PlanMCPStore) (*sdk.Server, error) {
	server := sdk.NewServer(&sdk.Implementation{Name: "step_worker", Version: "1.0.0"}, nil)

	outSpec, err := loadCardTool("step_submit_output", true)
	if err != nil {
		return nil, err
	}
	sdk.AddTool(server, outSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args service.StepSubmitOutputInput) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		if resolved.SessionRole != service.SessionRoleSwarmWorker {
			return mcpErrorResult(service.Fail("step_role_forbidden", 403, "仅 Swarm Worker 步骤会话可提交步骤成果"))
		}
		if err = service.ValidateSubmitStepOutput(&args); err != nil {
			return mcpErrorResult(err)
		}
		out, err := store.SubmitStepOutput(ctx, resolved.WorkspaceID, resolved.SessionID, args)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, out, nil
	})

	blockSpec, err := loadCardTool("step_report_blocker", true)
	if err != nil {
		return nil, err
	}
	sdk.AddTool(server, blockSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args service.StepReportBlockerInput) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		if resolved.SessionRole != service.SessionRoleSwarmWorker {
			return mcpErrorResult(service.Fail("step_role_forbidden", 403, "仅 Swarm Worker 步骤会话可上报卡点"))
		}
		if err = service.ValidateReportStepBlocker(&args); err != nil {
			return mcpErrorResult(err)
		}
		out, err := store.ReportStepBlocker(ctx, resolved.WorkspaceID, resolved.SessionID, args)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, out, nil
	})

	return server, nil
}

func buildReviewerServer(store service.PlanMCPStore) (*sdk.Server, error) {
	server := sdk.NewServer(&sdk.Implementation{Name: "reviewer", Version: "1.0.0"}, nil)

	verdictSpec, err := loadCardTool("task_card_submit_review_verdict", true)
	if err != nil {
		return nil, err
	}
	sdk.AddTool(server, verdictSpec, func(ctx context.Context, _ *sdk.CallToolRequest, args service.SubmitReviewVerdictInput) (*sdk.CallToolResult, any, error) {
		scope, ok := ctx.Value(scopeKey{}).(service.WorkScope)
		if !ok {
			return nil, nil, errors.New("unauthenticated")
		}
		resolved, err := store.ResolvePlanMCPScope(ctx, scope)
		if err != nil {
			return mcpErrorResult(err)
		}
		if resolved.SessionRole != service.SessionRoleReviewer {
			return mcpErrorResult(service.Fail("reviewer_role_forbidden", 403, "仅独立 Reviewer 审核会话可提交审核结论"))
		}
		if err = service.ValidateSubmitReviewVerdict(&args); err != nil {
			return mcpErrorResult(err)
		}
		out, err := store.SubmitReviewVerdict(ctx, resolved.WorkspaceID, resolved.SessionID, args)
		if err != nil {
			return mcpErrorResult(err)
		}
		return nil, out, nil
	})

	return server, nil
}
