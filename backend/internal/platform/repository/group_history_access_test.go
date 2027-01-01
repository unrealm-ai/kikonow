package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestPublicGroupHistorySourceGroupAccess(t *testing.T) {
	db, contacts, wecom, actor := wecomContactFixture(t)
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	feishu, err := contacts.Channels.Get(ctx, wecom.WorkspaceID, actor, wecom.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = (&ChannelGroupCache{DB: db}).PublishGroups(ctx, feishu, actor, service.ChannelGroupPage{
		Items: []service.ChannelGroupItem{{ID: "oc_a", Name: "A"}, {ID: "oc_b", Name: "B"}, {ID: "oc_c", Name: "C"}},
	}); err != nil {
		t.Fatal(err)
	}
	observeHistoryGroup(t, db, wecom.ID, "oc_b")
	observeHistoryGroup(t, db, wecom.ID, "oc_c")
	// The same group ID is allowed on one binding and denied on the other.
	// The deny list wins even for a group on the allow list.
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"all","allow_chat_ids":["oc_a","oc_b","oc_c"],"deny_chat_ids":["oc_b"]}' WHERE id=$1`, feishu.ID)
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"allowlist","allow_chat_ids":["oc_b"]}' WHERE id=$1`, wecom.ID)
	run, input := sharingConversationRun(t, db, feishu, service.SelectionRef{ExternalID: "oc_a"}, "chat")
	reviewExec(t, db, `INSERT INTO manager_channel_group_members(binding_id,identity_epoch,external_tenant_id,external_chat_id,member_id,present,watermark_ms)
 SELECT $1,$2,$3,'oc_c',p.external_user_id,false,1 FROM manager_inputs i JOIN manager_channel_principals p ON p.id=i.channel_principal_id WHERE i.id=$4`,
		feishu.ID, feishu.IdentityEpoch, feishu.TenantID, input)

	otherWorkspace := service.NewID()
	reviewExec(t, db, `INSERT INTO platform_workspaces(id,name) VALUES($1,'Other workspace')`, otherWorkspace)
	for _, workspace := range []string{feishu.WorkspaceID, otherWorkspace} {
		otherAgent, otherBinding := service.NewID(), service.NewID()
		reviewExec(t, db, `INSERT INTO platform_agents(id,workspace_id,name,version,config_version,admission_epoch,creator_account_id,follows_default_model)
 VALUES($1,$2,'Other employee',1,1,1,$3,true)`, otherAgent, workspace, actor)
		reviewExec(t, db, `INSERT INTO platform_channel_bindings(id,workspace_id,agent_id,provider,connection_generation,rules_version,config_revision,enabled,app_id,external_tenant_id,credential_ciphertext,trigger,history,access)
 SELECT $1,$2,$3,provider,1,1,1,true,app_id,external_tenant_id,credential_ciphertext,trigger,history,'{"mode":"all"}' FROM platform_channel_bindings WHERE id=$4`,
			otherBinding, workspace, otherAgent, feishu.ID)
		observeHistoryGroup(t, db, otherBinding, "oc_c")
		_, err := store.ChannelCLIHistory(ctx, run, "feishu", otherBinding, "oc_c")
		assertHistoryForbidden(t, "history_source_forbidden", err)
	}
	contexts, err := store.ListSharedHistoryContexts(ctx, run)
	if err != nil || len(contexts) != 3 {
		t.Fatalf("expected current Feishu group and two allowed sources: %+v, %v", contexts, err)
	}
	_, err = store.ChannelCLIHistory(ctx, run, "feishu", feishu.ID, "oc_b")
	assertHistoryForbidden(t, "history_source_forbidden", err)
	_, err = store.ChannelCLIHistory(ctx, run, "wecom", wecom.ID, "oc_c")
	assertHistoryForbidden(t, "history_source_forbidden", err)

	sources := []struct {
		binding             service.ChannelBinding
		chat, revokedAccess string
	}{
		{feishu, "oc_c", `{"mode":"all","allow_chat_ids":["oc_a"]}`},
		{wecom, "oc_b", `{"mode":"allowlist","allow_chat_ids":["oc_b"],"deny_chat_ids":["oc_b"]}`},
	}
	for _, source := range sources {
		t.Run(source.binding.Provider, func(t *testing.T) {
			binding, chat := source.binding, source.chat
			grant, err := store.ChannelCLIHistory(ctx, run, binding.Provider, binding.ID, chat)
			if err != nil || grant == "" {
				t.Fatalf("authorized group %s: %q, %v", chat, grant, err)
			}
			const attachment = "fixture-attachment"
			if err = store.ChannelCLIHistoryEvidence(ctx, run, binding.Provider, binding.ID, chat, grant, []string{attachment}); err != nil {
				t.Fatal(err)
			}
			if gotChat, gotGrant, err := store.ChannelCLIHistoryResource(ctx, run, binding.Provider, binding.ID, attachment); err != nil || gotChat != chat || gotGrant != grant {
				t.Fatalf("authorized attachment: %q, %q, %v", gotChat, gotGrant, err)
			}
			scope, err := store.SharedHistoryGrant(ctx, run, grant)
			if err != nil {
				t.Fatal(err)
			}
			end := time.Now().Add(-time.Second).UnixMilli()
			request := manager.SharedHistoryRequest{StartMS: end - 1000, EndMS: end, Limit: 1}
			query, err := store.RequestSharedGroupHistory(ctx, scope, request)
			if err != nil {
				t.Fatal(err)
			}
			reviewExec(t, db, `UPDATE manager_group_history_queries SET status='completed',snapshot='{"items":[{"id":"fixture","text":"fixture text"}]}',next_provider_cursor='next' WHERE id=$1`, query.ID)
			if page, err := store.ReadSharedGroupHistory(ctx, query.ID, input); err != nil || len(page.Items) != 1 {
				t.Fatalf("authorized cached page: %+v, %v", page, err)
			}
			if _, err = store.ContinueSharedGroupHistory(ctx, query.ID, input); err != nil {
				t.Fatal(err)
			}
			// Change just the list, so the revision check alone cannot hide a missing revocation check.
			reviewExec(t, db, `UPDATE platform_channel_bindings SET access=$2::jsonb WHERE id=$1`, binding.ID, source.revokedAccess)
			contexts, err := store.ListSharedHistoryContexts(ctx, run)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range contexts {
				if item.Ref == grant {
					t.Fatal("revoked source is still listed")
				}
			}
			_, err = store.SharedHistoryGrant(ctx, run, grant)
			assertHistoryForbidden(t, "history_source_forbidden", err)
			_, err = store.RequestSharedGroupHistory(ctx, scope, request)
			assertHistoryForbidden(t, "shared_history_execution_unavailable", err)
			_, err = store.ReadSharedGroupHistory(ctx, query.ID, input)
			assertHistoryForbidden(t, "shared_history_execution_unavailable", err)
			_, err = store.ContinueSharedGroupHistory(ctx, query.ID, input)
			assertHistoryForbidden(t, "shared_history_execution_unavailable", err)
			_, err = store.ChannelCLIHistory(ctx, run, binding.Provider, binding.ID, chat)
			assertHistoryForbidden(t, "history_source_forbidden", err)
			err = store.ChannelCLIHistoryEvidence(ctx, run, binding.Provider, binding.ID, chat, grant, []string{"late-attachment"})
			assertHistoryForbidden(t, "history_source_forbidden", err)
			_, _, err = store.ChannelCLIHistoryResource(ctx, run, binding.Provider, binding.ID, attachment)
			assertHistoryForbidden(t, "history_resource_forbidden", err)
		})
	}
}

func TestSharedHistoryCustomSourceGroupAccess(t *testing.T) {
	api, binding, actor, refs := sharingFixture(t)
	db := api.Store.(*GroupSharingStore).DB
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	policy := service.GroupSharingPut{Name: "Shared sources", Mode: "directed", Enabled: true}
	for _, ref := range refs {
		if ref.ExternalID == "oc_a" {
			policy.Targets = append(policy.Targets, ref)
		} else {
			policy.Sources = append(policy.Sources, ref)
		}
	}
	if _, err := api.Save(ctx, binding.WorkspaceID, actor, binding.AgentID, "", policy); err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"all","deny_chat_ids":["oc_b"]}' WHERE id=$1`, binding.ID)
	run, _ := sharingConversationRun(t, db, binding, policy.Targets[0], "chat")
	contexts, err := store.ListSharedHistoryContexts(ctx, run)
	if err != nil || len(contexts) != 2 {
		t.Fatalf("expected current group and authorized custom source: %+v, %v", contexts, err)
	}
	_, err = store.ChannelCLIHistory(ctx, run, "feishu", binding.ID, "oc_b")
	assertHistoryForbidden(t, "history_source_forbidden", err)
	grant, err := store.ChannelCLIHistory(ctx, run, "feishu", binding.ID, "oc_c")
	if err != nil || grant == "" {
		t.Fatalf("authorized custom source: %q, %v", grant, err)
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"all","deny_chat_ids":["oc_c"]}' WHERE id=$1`, binding.ID)
	_, err = store.SharedHistoryGrant(ctx, run, grant)
	assertHistoryForbidden(t, "history_source_forbidden", err)
	_, err = store.ChannelCLIHistory(ctx, run, "feishu", binding.ID, "oc_b")
	assertHistoryForbidden(t, "history_source_forbidden", err)
}

func TestPublicGroupHistoryCurrentGroupInFeishuTopic(t *testing.T) {
	api, binding, actor, _ := publicSharingFixture(t)
	db := api.Store.(*GroupSharingStore).DB
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	run, _ := sharingConversationRun(t, db, binding, service.SelectionRef{ExternalID: "oc_a"}, "chat")
	reviewExec(t, db, `UPDATE manager_conversations SET channel_thread_id='omt_fixture' WHERE id=(SELECT conversation_id FROM manager_sessions WHERE id=$1)`, run.SessionID)
	contexts, err := store.ListSharedHistoryContexts(ctx, run)
	if err != nil || len(contexts) != 3 {
		t.Fatalf("expected the current group once and both shared groups: %+v, %v", contexts, err)
	}
	for chat, ordinal := range map[string]int{"oc_a": -1, "oc_c": -2} {
		grant, err := store.ChannelCLIHistory(ctx, run, "feishu", binding.ID, chat)
		if err != nil {
			t.Fatalf("%s: %v", chat, err)
		}
		scope, err := store.SharedHistoryGrant(ctx, run, grant)
		if err != nil || scope.EdgeOrdinal != ordinal {
			t.Fatalf("%s: expected grant with ordinal %d, got %+v, %v", chat, ordinal, scope, err)
		}
	}
	if _, err = api.SetMode(ctx, binding.WorkspaceID, actor, binding.AgentID, service.GroupSharingMode{Mode: "isolated", Version: 1}); err != nil {
		t.Fatal(err)
	}
	contexts, err = store.ListSharedHistoryContexts(ctx, run)
	if err != nil || len(contexts) != 1 || contexts[0].Name != "Current group: oc_a" {
		t.Fatalf("isolated sharing in the topic should retain the current group: %+v, %v", contexts, err)
	}
}

func TestNativeCLIHistoryFreezesAfterLineageDenial(t *testing.T) {
	api, binding, _, _ := publicSharingFixture(t)
	db := api.Store.(*GroupSharingStore).DB
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	run, input := sharingConversationRun(t, db, binding, service.SelectionRef{ExternalID: "oc_a"}, "chat")
	const lateGroup = "oc_late"
	reviewExec(t, db, `INSERT INTO manager_group_sharing_lineage(workspace_id,destination_key,source_key,source_ref) VALUES (
 $1::uuid, jsonb_build_array($1::uuid::text,'feishu',$2::text,'group','chat_id','oc_b')::text,
 jsonb_build_array($1::uuid::text,'feishu',$2::text,'group','chat_id',$3::text)::text,'{}')`, binding.WorkspaceID, binding.TenantID, lateGroup)
	_, err := store.ChannelCLIHistory(ctx, run, "feishu", binding.ID, "oc_b")
	assertHistoryForbidden(t, "history_source_forbidden", err)

	observeHistoryGroup(t, db, binding.ID, lateGroup)
	for _, chat := range []string{lateGroup, "oc_b"} {
		_, err = store.ChannelCLIHistory(ctx, run, "feishu", binding.ID, chat)
		assertHistoryForbidden(t, "history_source_forbidden", err)
	}
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, input)
	reviewExec(t, db, `UPDATE manager_turns SET status='completed',finished_at=now() WHERE input_id=$1`, input)
	run.InputID = service.NewID()
	reviewExec(t, db, `INSERT INTO manager_inputs(id,workspace_id,session_id,channel_principal_id,channel_generation,admission_epoch,seq,text)
 SELECT $2,workspace_id,session_id,channel_principal_id,channel_generation,admission_epoch,2,'next input' FROM manager_inputs WHERE id=$1`, input, run.InputID)
	nextTurn := service.NewID()
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status)
 VALUES($1,$2,$3,$4,2,$5,1,'running')`, nextTurn, binding.WorkspaceID, run.SessionID, run.InputID, run.AssignmentID)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, run.SessionID, nextTurn)
	reviewExec(t, db, `UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, run.InputID, nextTurn)
	if grant, err := store.ChannelCLIHistory(ctx, run, "feishu", binding.ID, "oc_b"); err != nil || grant == "" {
		t.Fatalf("later input can use the newly discovered ancestor: %q, %v", grant, err)
	}
}

func TestNativeCLIHistoryRollsBackFreezeOnDatabaseError(t *testing.T) {
	api, binding, _, _ := publicSharingFixture(t)
	db := api.Store.(*GroupSharingStore).DB
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	run, input := sharingConversationRun(t, db, binding, service.SelectionRef{ExternalID: "oc_a"}, "chat")
	reviewExec(t, db, `ALTER TABLE manager_group_sharing_lineage ADD CONSTRAINT fixture_write_error CHECK (false)`)
	_, err := store.ChannelCLIHistory(ctx, run, "feishu", binding.ID, "oc_b")
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.ConstraintName != "fixture_write_error" {
		t.Fatalf("expected database error recording lineage, got %v", err)
	}
	var frozen bool
	if err = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM manager_group_history_grant_sets WHERE input_id=$1)`, input).Scan(&frozen); err != nil || frozen {
		t.Fatalf("failed transaction left a frozen grant set: %t, %v", frozen, err)
	}
}

func observeHistoryGroup(t *testing.T, db *sql.DB, bindingID, chat string) {
	t.Helper()
	reviewExec(t, db, `INSERT INTO platform_channel_observed_chats(binding_id,identity_epoch,external_tenant_id,external_chat_id)
 SELECT id,identity_epoch,external_tenant_id,$2 FROM platform_channel_bindings WHERE id=$1`, bindingID, chat)
}

func assertHistoryForbidden(t *testing.T, code string, err error) {
	t.Helper()
	if failure, ok := errors.AsType[*manager.Error](err); !ok || failure.Status != 403 || failure.Code != code {
		t.Fatalf("expected 403 %s, got %v", code, err)
	}
}
