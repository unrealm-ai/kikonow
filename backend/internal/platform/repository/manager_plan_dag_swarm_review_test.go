package repository

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func assertManagerErrCode(t *testing.T, err error, wantCode string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %q, got nil", wantCode)
	}
	var me *manager.Error
	if !errors.As(err, &me) || me.Code != wantCode {
		t.Fatalf("expected error code %q, got %v", wantCode, err)
	}
}

func TestPlanDagSwarmParallelReviewRejectReworkAndSoDGates(t *testing.T) {
	ctx := context.Background()
	db, sessions, _, w, owner, devAgent, _ := managerFixture(t)
	store := sessions.Store.(*managerrepo.Store)
	store.SnapshotCapabilities = SnapshotCapabilities

	// 1. Create an independent Reviewer AI employee in the same workspace.
	var modelID string
	if err := db.QueryRow(`SELECT model_profile_id FROM platform_agents WHERE id=$1`, devAgent).Scan(&modelID); err != nil {
		t.Fatal(err)
	}
	revEmp, err := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, w, owner, service.AgentCreate{
		Name: "Independent Reviewer", Role: "Code Reviewer", Instruction: "Audit code read-only", ModelProfileID: modelID,
	})
	if err != nil {
		t.Fatalf("create reviewer employee: %v", err)
	}
	reviewer := revEmp.ID

	// 2. Seed two workspace Skills (one inside ceiling, one outside) and one release MCP plugin with a shared workspace connection.
	skillAllowed, skillAllowedVer := service.NewID(), service.NewID()
	skillForbidden, skillForbiddenVer := service.NewID(), service.NewID()
	releasePlugin, releasePluginVer, releaseConn := service.NewID(), service.NewID(), service.NewID()
	seedTx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = seedTx.Rollback() }() //nolint:errcheck // Rollback after commit is a no-op.
	for _, sk := range []struct{ id, ver, name string }{
		{skillAllowed, skillAllowedVer, "Go Coding Guide"},
		{skillForbidden, skillForbiddenVer, "Forbidden Prod Secrets Guide"},
	} {
		if _, err = seedTx.Exec(`INSERT INTO platform_skills(id,workspace_id,name,description,enabled,version,current_version_id) VALUES($1,$2,$3,'desc',true,1,$4)`, sk.id, w, sk.name, sk.ver); err != nil {
			t.Fatal(err)
		}
		if _, err = seedTx.Exec(`INSERT INTO platform_skill_versions(id,workspace_id,skill_id,sequence,technical_name,description,manifest,source,storage_identity,key_prefix) VALUES($1,$2,$3,1,$4,'desc','{}','{}','local','test')`, sk.ver, w, sk.id, sk.name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = seedTx.Exec(`INSERT INTO platform_plugins(id,workspace_id,name,description,enabled,version,current_version_id) VALUES($1,$2,'Prod Deploy MCP','Deploy service',true,1,$3)`, releasePlugin, w, releasePluginVer); err != nil {
		t.Fatal(err)
	}
	if _, err = seedTx.Exec(`INSERT INTO platform_plugin_versions(id,workspace_id,plugin_id,version,name,description,endpoint,auth_type,distribution) VALUES($1,$2,$3,1,'Prod Deploy MCP','Deploy','https://deploy.example.test/mcp','none','manual')`, releasePluginVer, w, releasePlugin); err != nil {
		t.Fatal(err)
	}
	if err = seedTx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO platform_plugin_connections(id,workspace_id,agent_id,plugin_id,plugin_version_id,name,version,enabled,validated,tools,credential,validated_at,auth_method,default_connection)
 VALUES($1,$2,NULL,$3,$4,'Workspace Deploy',1,true,true,$5,'',now(),'none',true)`,
		releaseConn, w, releasePlugin, releasePluginVer, `[{"name":"deploy_prod","schema_digest":"sha256-deploy-1","read_only":false}]`); err != nil {
		t.Fatal(err)
	}

	// 3. Create a persistent Git sandbox in the workspace sandbox pool.
	gitSandbox, err := sessions.CreateWorkspaceSandbox(ctx, w, owner, manager.WorkspaceSandboxCreate{
		Name:          "Feature Repo Persistent",
		LifecycleKind: environment.LifecyclePersistent,
		RepoKind:      environment.RepoGit,
		KeepAlive:     true,
	})
	if err != nil {
		t.Fatalf("create persistent git sandbox: %v", err)
	}

	// 4. Configure Dev's workspace resource pool ceiling & Separation-of-Duties gates.
	policy, err := sessions.PutEmployeeResourcePolicy(ctx, w, owner, devAgent, manager.EmployeeResourcePolicyInput{
		SkillPolicy:  manager.ResourcePoolPolicyAllowlist,
		SkillIDs:     []string{skillAllowed},
		PluginPolicy: manager.ResourcePoolPolicyAll,
		SandboxPolicy: &manager.EmployeeSandboxPolicy{
			AllowEphemeral:              true,
			AllowedPersistentSandboxIDs: []string{gitSandbox.ID},
			DefaultAccessMode:           environment.AccessReadWrite,
		},
		SeparationOfDuties: &manager.SeparationOfDutiesPolicy{
			RequireReviewBeforePlugins:    []string{releasePlugin},
			RequireHumanGateBeforePlugins: []string{releasePlugin},
			AllowedReviewerIDs:            []string{reviewer},
		},
	})
	if err != nil || policy.SkillPolicy != manager.ResourcePoolPolicyAllowlist {
		t.Fatalf("put resource policy: %+v %v", policy, err)
	}

	poolCaps, err := sessions.ListEmployeePoolCapabilities(ctx, w, owner, devAgent)
	if err != nil {
		t.Fatalf("list pool capabilities: %v", err)
	}
	if len(poolCaps.Skills) != 1 || poolCaps.Skills[0].ID != skillAllowed {
		t.Fatalf("expected only skillAllowed in pool capabilities, got %+v", poolCaps.Skills)
	}
	if len(poolCaps.Plugins) != 1 || !poolCaps.Plugins[0].RequiresReviewGate || !poolCaps.Plugins[0].RequiresHumanGate {
		t.Fatalf("expected releasePlugin with SoD gate flags, got %+v", poolCaps.Plugins)
	}

	// 5. Create Dev's source chat session + task card.
	conv, err := sessions.ResolveWebConversation(ctx, w, owner, devAgent)
	if err != nil {
		t.Fatal(err)
	}
	chatSession, _, err := sessions.CreateSession(ctx, w, owner, "dag-chat-1", manager.CreateSession{
		ConversationID: conv.ID, Mode: "chat", Input: &struct {
			Text string `json:"text"`
		}{Text: "开发新功能并上线"},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_tasks(id,workspace_id,conversation_id,source_chat_session_id,source_chat_input_id,agent_id,card_title,card_edition,planning_state)
 VALUES($1,$2,$3,$4,$5,$6,'新功能开发',1,'started')`, taskID, w, conv.ID, chatSession.ID, chatSession.InitialInputID, devAgent); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO manager_task_card_editions(task_id,edition,requirements,state,result,progress) VALUES($1,1,'新功能开发','working','','{}'::jsonb)`, taskID); err != nil {
		t.Fatal(err)
	}

	// 6. Save Plan v1: cyclic depends_on must be rejected; valid DAG with reject_return succeeds.
	_, err = sessions.SaveTaskPlan(ctx, w, owner, taskID, manager.SaveTaskPlanInput{
		BasePlanVersion: 0,
		Summary:         "Cyclic plan",
		Nodes: []manager.TaskPlanNode{
			{NodeKey: "a", Title: "A", NodeKind: manager.PlanNodeSwarmAgent},
			{NodeKey: "b", Title: "B", NodeKind: manager.PlanNodeSwarmAgent},
		},
		Edges: []manager.TaskPlanEdge{
			{FromNodeKey: "a", ToNodeKey: "b", EdgeKind: manager.PlanEdgeDependsOn},
			{FromNodeKey: "b", ToNodeKey: "a", EdgeKind: manager.PlanEdgeDependsOn},
		},
	})
	assertManagerErrCode(t, err, "plan_dag_cycle")

	v1, err := sessions.SaveTaskPlan(ctx, w, owner, taskID, manager.SaveTaskPlanInput{
		BasePlanVersion: 0,
		Summary:         "新功能开发初始计划 v1",
		Nodes: []manager.TaskPlanNode{
			{NodeKey: "code", Title: "写代码", NodeKind: manager.PlanNodeSwarmAgent, WorkerArchetype: "coder"},
			{NodeKey: "test", Title: "写测试", NodeKind: manager.PlanNodeSwarmAgent, WorkerArchetype: "tester"},
			{NodeKey: "self_test", Title: "自测", NodeKind: manager.PlanNodeSwarmAgent, WorkerArchetype: "checker"},
			{NodeKey: "review", Title: "代码审核", NodeKind: manager.PlanNodeEmployeeReview, TargetEmployeeID: &reviewer},
			{NodeKey: "boss_approval", Title: "老板确认上线", NodeKind: manager.PlanNodeHumanGate},
			{NodeKey: "deploy", Title: "发布上线", NodeKind: manager.PlanNodePlannedWave, WorkerArchetype: "deployer"},
		},
		Edges: []manager.TaskPlanEdge{
			{FromNodeKey: "code", ToNodeKey: "self_test", EdgeKind: manager.PlanEdgeDependsOn},
			{FromNodeKey: "test", ToNodeKey: "self_test", EdgeKind: manager.PlanEdgeDependsOn},
			{FromNodeKey: "self_test", ToNodeKey: "review", EdgeKind: manager.PlanEdgeDependsOn},
			{FromNodeKey: "review", ToNodeKey: "code", EdgeKind: manager.PlanEdgeRejectReturn},
			{FromNodeKey: "review", ToNodeKey: "boss_approval", EdgeKind: manager.PlanEdgeDependsOn},
			{FromNodeKey: "boss_approval", ToNodeKey: "deploy", EdgeKind: manager.PlanEdgeDependsOn},
		},
	})
	if err != nil || v1.PlanVersion != 1 || len(v1.Nodes) != 6 {
		t.Fatalf("save plan v1: %+v %v", v1, err)
	}
	// Stale CAS version must fail with 409 plan_version_conflict.
	_, err = sessions.SaveTaskPlan(ctx, w, owner, taskID, manager.SaveTaskPlanInput{
		BasePlanVersion: 0,
		Summary:         "Stale plan",
		Nodes:           []manager.TaskPlanNode{{NodeKey: "x", Title: "X", NodeKind: manager.PlanNodeSwarmAgent}},
	})
	assertManagerErrCode(t, err, "plan_version_conflict")

	// 7. Resource pool ceiling check & SoD review gate enforcement before dispatch.
	_, err = sessions.DispatchSwarmSteps(ctx, w, owner, taskID, manager.DispatchStepsInput{
		Steps: []manager.DispatchStepSpec{{
			NodeKey:       "code",
			Archetype:     "coder",
			Instructions:  "try forbidden skill",
			LeaseSkillIDs: []string{skillForbidden},
		}},
	})
	assertManagerErrCode(t, err, "lease_skill_exceeds_ceiling")

	_, err = sessions.DispatchSwarmSteps(ctx, w, owner, taskID, manager.DispatchStepsInput{
		Steps: []manager.DispatchStepSpec{{
			NodeKey:      "deploy",
			Archetype:    "deployer",
			Instructions: "try early deploy before review",
			LeaseMCPTools: []manager.StepLeaseMCPTool{
				{PluginID: releasePlugin, ToolNames: []string{"deploy_prod"}},
			},
		}},
	})
	assertManagerErrCode(t, err, "review_gate_required")

	// 8. Dispatch parallel Swarm workers (code + test) on shared persistent Git sandbox with separate git_worktree branches.
	runs, err := sessions.DispatchSwarmSteps(ctx, w, owner, taskID, manager.DispatchStepsInput{
		Steps: []manager.DispatchStepSpec{
			{
				NodeKey:        "code",
				Archetype:      "coder",
				Instructions:   "实现新功能核心逻辑",
				BuiltinProfile: manager.BuiltinProfileRWFull,
				LeaseSkillIDs:  []string{skillAllowed},
				SandboxBinding: &manager.StepSandboxBinding{
					Mode:            environment.LifecyclePersistent,
					SandboxID:       gitSandbox.ID,
					IsolationMode:   environment.IsolationGitWorktree,
					WorktreeRelPath: ".kiko-worktrees/step-code-1",
					WorktreeBranch:  "kiko/step-code-1",
				},
			},
			{
				NodeKey:        "test",
				Archetype:      "tester",
				Instructions:   "编写单元测试（禁止 Bash）",
				BuiltinProfile: manager.BuiltinProfileRWNoBash,
				SandboxBinding: &manager.StepSandboxBinding{
					Mode:            environment.LifecyclePersistent,
					SandboxID:       gitSandbox.ID,
					IsolationMode:   environment.IsolationGitWorktree,
					WorktreeRelPath: ".kiko-worktrees/step-test-1",
					WorktreeBranch:  "kiko/step-test-1",
				},
			},
		},
	})
	if err != nil || len(runs) != 2 {
		t.Fatalf("dispatch parallel swarm steps: %+v %v", runs, err)
	}
	codeRun, testRun := runs[0], runs[1]
	if codeRun.BatchID == nil || testRun.BatchID == nil || *codeRun.BatchID != *testRun.BatchID {
		t.Fatalf("expected shared batch_id for parallel steps, got %v vs %v", codeRun.BatchID, testRun.BatchID)
	}

	// Register Engine & dispatch to verify sandbox descriptor carries disable_bash for testRun (rw_no_bash).
	engID := service.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engID, HostID: "dag-host", Endpoint: "http://127.0.0.1:1", Capacity: 10}); err != nil {
		t.Fatal(err)
	}
	if err = store.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}
	descs, err := store.Sandboxes(ctx, engID, gitSandbox.ID)
	if err != nil || len(descs) != 1 {
		t.Fatalf("read gitSandbox descriptor: %+v %v", descs, err)
	}
	var sawTestDisableBash bool
	for _, s := range descs[0].Sessions {
		if s.SessionID == *testRun.SessionID && s.DisableBash && !s.IsReadOnly() {
			sawTestDisableBash = true
		}
	}
	if !sawTestDisableBash {
		t.Fatalf("expected rw_no_bash session to set disable_bash=true in descriptor: %+v", descs[0].Sessions)
	}

	// 9. Complete codeRun first -> fan-in batching must NOT wake Dev while testRun is still running.
	if _, err = sessions.SubmitStepOutput(ctx, w, *codeRun.SessionID, manager.StepSubmitOutputInput{
		Summary:   "核心逻辑已完成",
		GitBranch: "kiko/step-code-1",
		GitCommit: "abc1234",
	}); err != nil {
		t.Fatalf("submit code output: %v", err)
	}
	var wakeCount int
	if err = db.QueryRow(`SELECT count(*) FROM manager_inputs WHERE session_id=$1 AND source_kind='orchestrator_wake'`, chatSession.ID).Scan(&wakeCount); err != nil {
		t.Fatal(err)
	}
	if wakeCount != 0 {
		t.Fatalf("expected 0 orchestrator_wake inputs while parallel sibling still running, got %d", wakeCount)
	}

	// Complete testRun -> now BOTH siblings are done, so exactly ONE batched orchestrator_wake arrives!
	if _, err = sessions.SubmitStepOutput(ctx, w, *testRun.SessionID, manager.StepSubmitOutputInput{
		Summary:   "单元测试全部编写完成",
		GitBranch: "kiko/step-test-1",
		GitCommit: "def5678",
	}); err != nil {
		t.Fatalf("submit test output: %v", err)
	}
	var wakeInputID, wakeText string
	var wakeSilent bool
	if err = db.QueryRow(`SELECT id,text,channel_silent FROM manager_inputs WHERE session_id=$1 AND source_kind='orchestrator_wake' ORDER BY seq DESC LIMIT 1`, chatSession.ID).Scan(&wakeInputID, &wakeText, &wakeSilent); err != nil {
		t.Fatalf("expected orchestrator_wake input after batch completion: %v", err)
	}
	if !wakeSilent || !strings.Contains(wakeText, "kiko/step-code-1") || !strings.Contains(wakeText, "kiko/step-test-1") {
		t.Fatalf("unexpected batched wake input: silent=%v text=%s", wakeSilent, wakeText)
	}

	// Verify Orchestrator Wake HarnessConfig & Guardrail 1 (Single-Card Lock) on Delegation!
	if _, err = db.Exec(`UPDATE manager_sessions SET engine_id=$2,assignment_id=$3,generation=generation+1,active_turn_id=NULL WHERE id=$1`, chatSession.ID, engID, service.NewID()); err != nil {
		t.Fatal(err)
	}
	var chatAssign string
	var chatGen int64
	if err = db.QueryRow(`SELECT assignment_id,generation FROM manager_sessions WHERE id=$1`, chatSession.ID).Scan(&chatAssign, &chatGen); err != nil {
		t.Fatal(err)
	}
	wakeTurnID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,status,assignment_id,generation) VALUES($1,$2,$3,$4,99,'running',$5,$6)`, wakeTurnID, w, chatSession.ID, wakeInputID, chatAssign, chatGen); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, chatSession.ID, wakeTurnID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, wakeInputID, wakeTurnID); err != nil {
		t.Fatal(err)
	}
	hcfg, _, err := store.HarnessConfig(ctx, engID, chatSession.ID, chatAssign, chatGen, wakeInputID)
	if err != nil {
		t.Fatalf("HarnessConfig for orchestrator_wake: %v", err)
	}
	if !hcfg.OrchestratorWake || hcfg.OrchestratorFocusTaskID != taskID || !hcfg.ChatExecution || hcfg.ReportOnly {
		t.Fatalf("unexpected orchestrator wake harness config: wake=%v focus=%s exec=%v reportOnly=%v", hcfg.OrchestratorWake, hcfg.OrchestratorFocusTaskID, hcfg.ChatExecution, hcfg.ReportOnly)
	}
	// Guardrail 1: Delegation during orchestrator wake MUST block creating unrelated tasks!
	del := &manager.Delegation{Manager: sessions, Store: store, Secret: strings.Repeat("k", 32)}
	scope, err := store.DelegationSource(ctx, manager.DelegationIdentity{SessionID: chatSession.ID, EngineID: engID, AssignmentID: chatAssign, Generation: chatGen, InputID: wakeInputID})
	if err != nil || !scope.OrchestratorWake || scope.FocusTaskID != taskID {
		t.Fatalf("DelegationSource for orchestrator_wake: %+v %v", scope, err)
	}
	_, err = del.Call(ctx, scope, "create_session", manager.DelegationArgs{Instruction: "unrelated side task"})
	assertManagerErrCode(t, err, "orchestrator_scope_violation")

	// Mark wake turn completed so chat session is clean for subsequent wakes.
	if _, err = db.Exec(`UPDATE manager_turns SET status='completed',finished_at=now() WHERE id=$1`, wakeTurnID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE manager_sessions SET active_turn_id=NULL WHERE id=$1`, chatSession.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE manager_inputs SET status='processed' WHERE id=$1`, wakeInputID); err != nil {
		t.Fatal(err)
	}

	// 10. Independent Reviewer dispatch: self-review MUST be rejected; distinct Reviewer attaches RO without stealing ownership!
	_, err = sessions.DispatchReviewStep(ctx, w, owner, taskID, manager.DispatchReviewStepInput{
		NodeKey:          "review",
		TargetEmployeeID: devAgent,
		Instructions:     "self review should fail",
	})
	assertManagerErrCode(t, err, "reviewer_must_be_independent")

	revRun1, err := sessions.DispatchReviewStep(ctx, w, owner, taskID, manager.DispatchReviewStepInput{
		NodeKey:          "review",
		TargetEmployeeID: reviewer,
		Instructions:     "请只读验收本次新功能提交",
	})
	if err != nil || revRun1.SessionRole != manager.SessionRoleReviewer || revRun1.SandboxID == nil || *revRun1.SandboxID != gitSandbox.ID {
		t.Fatalf("dispatch review step: %+v %v", revRun1, err)
	}
	// Verify task card ownership stayed with Dev, attachment is RO, and lease is ro_no_bash.
	var taskOwner, attAccess, leaseProfile string
	if err = db.QueryRow(`SELECT agent_id FROM manager_tasks WHERE id=$1`, taskID).Scan(&taskOwner); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT access_mode FROM manager_sandbox_attachments WHERE id=$1`, *revRun1.SandboxAttachmentID).Scan(&attAccess); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT builtin_profile FROM manager_step_capability_leases WHERE id=$1`, *revRun1.CapabilityLeaseID).Scan(&leaseProfile); err != nil {
		t.Fatal(err)
	}
	if taskOwner != devAgent || attAccess != environment.AccessReadOnly || leaseProfile != manager.BuiltinProfileRONoBash {
		t.Fatalf("expected dev owner + RO attachment + ro_no_bash lease, got owner=%s access=%s profile=%s", taskOwner, attAccess, leaseProfile)
	}

	// 11. Reviewer rejects with structured issues -> wakes Dev, releases RO attachment & revokes Reviewer lease.
	revDone1, err := sessions.SubmitReviewVerdict(ctx, w, *revRun1.SessionID, manager.SubmitReviewVerdictInput{
		Verdict: "rejected",
		Summary: "发现边界空指针风险，请修复后重审",
		Issues: []manager.ReviewIssue{
			{File: "internal/handler.go", Line: 42, Severity: "critical", Comment: "缺少 nil 校验"},
		},
	})
	if err != nil || revDone1.Status != "rejected" || revDone1.ReviewVerdict != "rejected" {
		t.Fatalf("submit review rejection: %+v %v", revDone1, err)
	}
	var attState, leaseState, latestWake string
	if err = db.QueryRow(`SELECT state FROM manager_sandbox_attachments WHERE id=$1`, *revRun1.SandboxAttachmentID).Scan(&attState); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT state FROM manager_step_capability_leases WHERE id=$1`, *revRun1.CapabilityLeaseID).Scan(&leaseState); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT text FROM manager_inputs WHERE session_id=$1 AND source_kind='orchestrator_wake' ORDER BY seq DESC LIMIT 1`, chatSession.ID).Scan(&latestWake); err != nil {
		t.Fatal(err)
	}
	if attState != "released" || leaseState != "revoked" || !strings.Contains(latestWake, "review_rejected") || !strings.Contains(latestWake, "internal/handler.go") {
		t.Fatalf("expected released RO attachment, revoked lease, and review_rejected wake; got att=%s lease=%s wake=%s", attState, leaseState, latestWake)
	}

	// 12. Dev revises Plan v1 -> v2 (adds fix_nil node) and verifies computed Diff!
	v2, err := sessions.SaveTaskPlan(ctx, w, owner, taskID, manager.SaveTaskPlanInput{
		BasePlanVersion: 1,
		ChangeReason:    "响应 Reviewer 退回意见，增加空指针修复步骤",
		Summary:         "新功能开发修复计划 v2",
		Nodes: []manager.TaskPlanNode{
			{NodeKey: "code", Title: "写代码", NodeKind: manager.PlanNodeSwarmAgent, WorkerArchetype: "coder", Status: "passed"},
			{NodeKey: "test", Title: "写测试", NodeKind: manager.PlanNodeSwarmAgent, WorkerArchetype: "tester", Status: "passed"},
			{NodeKey: "fix_nil", Title: "修复空指针校验", NodeKind: manager.PlanNodeSwarmAgent, WorkerArchetype: "coder"},
			{NodeKey: "review", Title: "代码审核", NodeKind: manager.PlanNodeEmployeeReview, TargetEmployeeID: &reviewer},
			{NodeKey: "boss_approval", Title: "老板确认上线", NodeKind: manager.PlanNodeHumanGate},
			{NodeKey: "deploy", Title: "发布上线", NodeKind: manager.PlanNodePlannedWave, WorkerArchetype: "deployer"},
		},
		Edges: []manager.TaskPlanEdge{
			{FromNodeKey: "code", ToNodeKey: "fix_nil", EdgeKind: manager.PlanEdgeDependsOn},
			{FromNodeKey: "fix_nil", ToNodeKey: "review", EdgeKind: manager.PlanEdgeDependsOn},
			{FromNodeKey: "review", ToNodeKey: "boss_approval", EdgeKind: manager.PlanEdgeDependsOn},
			{FromNodeKey: "boss_approval", ToNodeKey: "deploy", EdgeKind: manager.PlanEdgeDependsOn},
		},
	})
	if err != nil || v2.PlanVersion != 2 {
		t.Fatalf("save plan v2: %+v %v", v2, err)
	}
	planDetail, err := sessions.GetTaskPlan(ctx, w, owner, taskID)
	if err != nil || len(planDetail.Versions) != 2 || planDetail.Versions[1].Diff == nil || len(planDetail.Versions[1].Diff.AddedNodes) != 1 || planDetail.Versions[1].Diff.AddedNodes[0] != "fix_nil" {
		t.Fatalf("unexpected plan detail / diff: %+v %v", planDetail, err)
	}

	// 13. Reviewer approves attempt #2 -> unlocks review gate, now human gate blocks deploy until boss approves!
	revRun2, err := sessions.DispatchReviewStep(ctx, w, owner, taskID, manager.DispatchReviewStepInput{
		NodeKey:          "review",
		TargetEmployeeID: reviewer,
		Instructions:     "复审空指针修复",
	})
	if err != nil || revRun2.Attempt != 2 {
		t.Fatalf("dispatch review attempt 2: %+v %v", revRun2, err)
	}
	if _, err = sessions.SubmitReviewVerdict(ctx, w, *revRun2.SessionID, manager.SubmitReviewVerdictInput{
		Verdict: "approved",
		Summary: "修复完整，验收通过",
	}); err != nil {
		t.Fatalf("submit review approval: %v", err)
	}

	// Dispatch deploy BEFORE human confirmation -> review gate passes, human_gate_required blocks!
	_, err = sessions.DispatchSwarmSteps(ctx, w, owner, taskID, manager.DispatchStepsInput{
		Steps: []manager.DispatchStepSpec{{
			NodeKey:      "deploy",
			Archetype:    "deployer",
			Instructions: "尝试在老板确认前发布",
			LeaseMCPTools: []manager.StepLeaseMCPTool{
				{PluginID: releasePlugin, ToolNames: []string{"deploy_prod"}},
			},
		}},
	})
	assertManagerErrCode(t, err, "human_gate_required")

	// Record boss human confirmation approval on the task card.
	hrID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_human_requests(
 id,workspace_id,session_id,agent_id,turn_id,input_id,authority_input_id,recipient,rules_version,question,stop_revision,state,answer,card_task_id,card_edition,answered_at)
 VALUES($1,$2,$3,$4,$5,$6,$6,'{"kind":"web"}'::jsonb,1,'{"question":"确认上线？","answer_type":"decision"}'::jsonb,0,'approved','{"decision":"approve"}'::jsonb,$7,1,now())`,
		hrID, w, chatSession.ID, devAgent, wakeTurnID, chatSession.InitialInputID, taskID); err != nil {
		t.Fatal(err)
	}

	// Now deploy step with releasePlugin + ephemeral sandbox MUST succeed!
	deployRuns, err := sessions.DispatchSwarmSteps(ctx, w, owner, taskID, manager.DispatchStepsInput{
		Steps: []manager.DispatchStepSpec{{
			NodeKey:      "deploy",
			Archetype:    "deployer",
			Instructions: "执行生产发布",
			LeaseMCPTools: []manager.StepLeaseMCPTool{
				{PluginID: releasePlugin, ToolNames: []string{"deploy_prod"}},
			},
			SandboxBinding: &manager.StepSandboxBinding{
				Mode:          environment.LifecycleEphemeral,
				IsolationMode: environment.IsolationShared,
			},
		}},
	})
	if err != nil || len(deployRuns) != 1 || deployRuns[0].CapabilityLeaseID == nil || deployRuns[0].SandboxID == nil {
		t.Fatalf("dispatch gated deploy step after review+human gates: %+v %v", deployRuns, err)
	}
	// Verify synthesized_capabilities pinned ONLY releasePlugin + deploy_prod + workspace AccountPin.
	var rawSynth []byte
	if err = db.QueryRow(`SELECT synthesized_capabilities FROM manager_step_capability_leases WHERE id=$1`, *deployRuns[0].CapabilityLeaseID).Scan(&rawSynth); err != nil {
		t.Fatal(err)
	}
	var synthCaps service.ExecutionCapabilities
	if err = json.Unmarshal(rawSynth, &synthCaps); err != nil {
		t.Fatal(err)
	}
	if len(synthCaps.Packages) != 1 || len(synthCaps.Packages[0].Plugins) != 1 || synthCaps.Packages[0].Plugins[0].PluginID != releasePlugin || len(synthCaps.Accounts) != 1 || synthCaps.Accounts[0].ID != releaseConn {
		t.Fatalf("unexpected synthesized step lease capabilities: %+v", synthCaps)
	}

	// Completing deploy destroys its ephemeral sandbox automatically.
	if _, err = sessions.SubmitStepOutput(ctx, w, *deployRuns[0].SessionID, manager.StepSubmitOutputInput{
		Summary: "生产发布完成",
	}); err != nil {
		t.Fatalf("submit deploy output: %v", err)
	}
	var ephLifecycle string
	if err = db.QueryRow(`SELECT lifecycle FROM manager_conversation_sandboxes WHERE id=$1`, *deployRuns[0].SandboxID).Scan(&ephLifecycle); err != nil {
		t.Fatal(err)
	}
	if ephLifecycle != "destroyed" {
		t.Fatalf("expected ephemeral step sandbox to be destroyed after completion, got %s", ephLifecycle)
	}
}

func TestPlanDagBlockerImmediateWakeAndAutoWakeBudgetCircuitBreaker(t *testing.T) {
	ctx := context.Background()
	db, sessions, _, w, owner, devAgent, _ := managerFixture(t)
	store := sessions.Store.(*managerrepo.Store)

	conv, err := sessions.ResolveWebConversation(ctx, w, owner, devAgent)
	if err != nil {
		t.Fatal(err)
	}
	chatSession, _, err := sessions.CreateSession(ctx, w, owner, "budget-chat", manager.CreateSession{
		ConversationID: conv.ID, Mode: "chat", Input: &struct {
			Text string `json:"text"`
		}{Text: "跑检查"},
	})
	if err != nil {
		t.Fatal(err)
	}
	taskID := service.NewID()
	if _, err = db.Exec(`INSERT INTO manager_tasks(id,workspace_id,conversation_id,source_chat_session_id,source_chat_input_id,agent_id,card_title,card_edition,planning_state,auto_wake_budget)
 VALUES($1,$2,$3,$4,$5,$6,'预算验证任务',1,'started',1)`, taskID, w, conv.ID, chatSession.ID, chatSession.InitialInputID, devAgent); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO manager_task_card_editions(task_id,edition,requirements,state,result,progress) VALUES($1,1,'预算验证任务','working','','{}'::jsonb)`, taskID); err != nil {
		t.Fatal(err)
	}
	if _, err = sessions.SaveTaskPlan(ctx, w, owner, taskID, manager.SaveTaskPlanInput{
		BasePlanVersion: 0,
		Summary:         "并行两步",
		Nodes: []manager.TaskPlanNode{
			{NodeKey: "s1", Title: "步骤一", NodeKind: manager.PlanNodeSwarmAgent},
			{NodeKey: "s2", Title: "步骤二", NodeKind: manager.PlanNodeSwarmAgent},
		},
	}); err != nil {
		t.Fatal(err)
	}
	runs, err := sessions.DispatchSwarmSteps(ctx, w, owner, taskID, manager.DispatchStepsInput{
		Steps: []manager.DispatchStepSpec{
			{NodeKey: "s1", Archetype: "coder", Instructions: "step 1"},
			{NodeKey: "s2", Archetype: "tester", Instructions: "step 2"},
		},
	})
	if err != nil || len(runs) != 2 {
		t.Fatalf("dispatch steps: %+v %v", runs, err)
	}

	// Blocker on s1 wakes immediately even though s2 is still running (wake #1 <= budget 1 -> silent=true).
	if _, err = sessions.ReportStepBlocker(ctx, w, *runs[0].SessionID, manager.StepReportBlockerInput{
		BlockerCode: "missing_permission",
		Detail:      "缺少 staging 凭证",
	}); err != nil {
		t.Fatalf("report blocker s1: %v", err)
	}
	var silent1 bool
	var wake1Text string
	if err = db.QueryRow(`SELECT channel_silent,text FROM manager_inputs WHERE session_id=$1 AND source_kind='orchestrator_wake' ORDER BY seq DESC LIMIT 1`, chatSession.ID).Scan(&silent1, &wake1Text); err != nil {
		t.Fatal(err)
	}
	if !silent1 || !strings.Contains(wake1Text, "step_blocked") || !strings.Contains(wake1Text, "missing_permission") {
		t.Fatalf("unexpected immediate blocker wake: silent=%v text=%s", silent1, wake1Text)
	}

	// Completing s2 triggers wake #2 (> budget 1) -> budget_exhausted=true, channel_silent=false, HarnessConfig downgrades to ReportOnly!
	if _, err = sessions.SubmitStepOutput(ctx, w, *runs[1].SessionID, manager.StepSubmitOutputInput{Summary: "step 2 done"}); err != nil {
		t.Fatalf("submit s2: %v", err)
	}
	var wake2ID, wake2Text string
	var silent2 bool
	if err = db.QueryRow(`SELECT id,channel_silent,text FROM manager_inputs WHERE session_id=$1 AND source_kind='orchestrator_wake' ORDER BY seq DESC LIMIT 1`, chatSession.ID).Scan(&wake2ID, &silent2, &wake2Text); err != nil {
		t.Fatal(err)
	}
	if silent2 || !strings.Contains(wake2Text, `"budget_exhausted":true`) {
		t.Fatalf("expected non-silent budget-exhausted wake, got silent=%v text=%s", silent2, wake2Text)
	}

	engID := service.NewID()
	if err = store.RegisterEngine(ctx, manager.Engine{ID: engID, HostID: "budget-host", Endpoint: "http://127.0.0.1:1", Capacity: 4}); err != nil {
		t.Fatal(err)
	}
	assignID := service.NewID()
	turnID := service.NewID()
	if _, err = db.Exec(`UPDATE manager_sessions SET engine_id=$2,assignment_id=$3,generation=2,active_turn_id=NULL WHERE id=$1`, chatSession.ID, engID, assignID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,status,assignment_id,generation) VALUES($1,$2,$3,$4,2,'running',$5,2)`, turnID, w, chatSession.ID, wake2ID, assignID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, chatSession.ID, turnID); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, wake2ID, turnID); err != nil {
		t.Fatal(err)
	}
	hcfg, _, err := store.HarnessConfig(ctx, engID, chatSession.ID, assignID, 2, wake2ID)
	if err != nil {
		t.Fatalf("HarnessConfig budget exhausted: %v", err)
	}
	if !hcfg.ReportOnly || hcfg.ChatExecution {
		t.Fatalf("Guardrail 4 failed: expected ReportOnly=true and ChatExecution=false when auto_wake_count > budget, got reportOnly=%v exec=%v", hcfg.ReportOnly, hcfg.ChatExecution)
	}

	// Submitting a fresh human user message resets auto_wake_count back to 0!
	if _, _, err = sessions.SubmitInput(ctx, w, owner, chatSession.ID, "human-reset-1", "我已补充凭证，请继续"); err != nil {
		t.Fatalf("submit human input: %v", err)
	}
	var resetCount int
	if err = db.QueryRow(`SELECT auto_wake_count FROM manager_tasks WHERE id=$1`, taskID).Scan(&resetCount); err != nil {
		t.Fatal(err)
	}
	if resetCount != 0 {
		t.Fatalf("expected human user input to reset auto_wake_count to 0, got %d", resetCount)
	}
}
