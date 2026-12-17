package repository

import (
	"database/sql"
	"testing"

	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

type legacyWorkHistoryFixture struct {
	db                           *sql.DB
	manager                      *manager.Service
	workspace, actor, item, task string
	t                            *testing.T
}

func (f legacyWorkHistoryFixture) check(err error) {
	f.t.Helper()
	if err != nil {
		f.t.Fatal(err)
	}
}

// Seed persisted records directly. Historical rendering must not require
// enabling the retired execution or write APIs.
func seedLegacyWorkHistory(t *testing.T) legacyWorkHistoryFixture {
	t.Helper()
	db, m, _, workspace, actor, employee, _ := managerFixture(t)
	ctx := t.Context()
	f := legacyWorkHistoryFixture{db: db, manager: m, workspace: workspace, actor: actor, item: manager.NewID(), t: t}
	var profile string
	f.check(db.QueryRow("SELECT model_profile_id FROM platform_agents WHERE id=$1", employee).Scan(&profile))
	receiver, err := (&service.AgentService{Store: NewAgentStore(db)}).Create(ctx, workspace, actor, service.AgentCreate{Name: "Checklist reviewer", ModelProfileID: profile})
	f.check(err)
	space, _, err := m.CreateTaskSpace(ctx, workspace, actor, "legacy-read-space", manager.TaskSpaceCreate{AgentID: employee})
	f.check(err)
	_, err = m.GrantTaskSpaceAgent(ctx, workspace, actor, space.ID, receiver.ID, manager.TaskSpaceGrant{Version: space.Version, Enabled: true})
	f.check(err)
	task := func(agent, key string) manager.Session {
		t.Helper()
		session, _, err := m.CreateSession(ctx, workspace, actor, key, manager.CreateSession{TaskSpaceID: space.ID, AgentID: agent, Mode: "task", Input: &struct {
			Text string `json:"text"`
		}{Text: "Historical checklist"}})
		f.check(err)
		return session
	}
	root, child := task(employee, "legacy-read-root"), task(receiver.ID, "legacy-read-child")
	f.task = *root.TaskID
	turn := reviewStartTurn(t, db, workspace, root.ID, *root.InitialInputID, manager.NewID(), 1)
	reviewFinishTurn(t, db, root.ID, *root.InitialInputID, turn)
	assignment := manager.NewID()
	reviewExec(t, db, `INSERT INTO manager_work_items(id,workspace_id,root_session_id,root_turn_id,authority_input_id,root_stop_revision,task_space_id,title,goal,criteria,status) VALUES($1,$2,$3,$4,$5,0,$6,'Checklist','Review checklist','Check disk space','working')`, f.item, workspace, root.ID, turn, *root.InitialInputID, space.ID)
	reviewExec(t, db, `INSERT INTO manager_work_assignments(id,work_item_id,source_agent_id,target_agent_id,session_id,summary) VALUES($1,$2,$3,$4,$5,'Checklist')`, assignment, f.item, employee, receiver.ID, child.ID)
	reviewExec(t, db, `UPDATE manager_work_items SET current_assignment_id=$2 WHERE id=$1`, f.item, assignment)
	reviewExec(t, db, `UPDATE manager_inputs SET work_assignment_id=$2,submitted_by=NULL,source_kind='work_item_assignment',delivery_mode='queue' WHERE id=$1`, *child.InitialInputID, assignment)
	reviewExec(t, db, `UPDATE manager_sessions SET required_actions=jsonb_build_array(jsonb_build_object('type','work_item','request_id',$2::text,'message','历史事项接手')) WHERE id=$1`, root.ID, f.item)
	return f
}
