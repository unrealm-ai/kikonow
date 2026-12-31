package repository

import (
	"context"
	"testing"

	managerrepo "github.com/unrealm-ai/kikonow/backend/internal/manager/repository"
	"github.com/unrealm-ai/kikonow/backend/internal/platform/service"
)

func TestNativeCLIHistoryAuthorizationAndAttachmentEvidence(t *testing.T) {
	api, b, actor, refs := sharingFixture(t)
	db := api.Store.(*GroupSharingStore).DB
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"all"}' WHERE id=$1`, b.ID)
	policy, err := api.Save(ctx, b.WorkspaceID, actor, b.AgentID, "", service.GroupSharingPut{Name: "A to B", Mode: "directed", Enabled: true, Sources: []service.SelectionRef{refs[0]}, Targets: []service.SelectionRef{refs[1]}})
	if err != nil {
		t.Fatal(err)
	}
	run, _ := sharingConversationRun(t, db, b, refs[1], "chat")
	if _, err = store.ChannelCLIHistory(ctx, run, "feishu", b.ID, refs[2].ExternalID); err == nil {
		t.Fatal("unshared group accessible")
	}
	if _, err = store.ChannelCLIHistory(ctx, run, "feishu", b.ID, "oc_other_dm"); err == nil {
		t.Fatal("arbitrary DM accessible")
	}
	if _, err = store.ChannelCLIHistory(ctx, run, "feishu", b.ID, refs[1].ExternalID); err != nil {
		t.Fatal("own group denied", err)
	}
	grant, err := store.ChannelCLIHistory(ctx, run, "feishu", b.ID, refs[0].ExternalID)
	if err != nil || grant == "" {
		t.Fatal("shared source denied", err)
	}
	if err = store.ChannelCLIHistoryEvidence(ctx, run, "feishu", b.ID, refs[0].ExternalID, grant, []string{"om_fixture"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.ChannelCLIHistoryResource(ctx, run, "feishu", b.ID, "om_fixture"); err != nil {
		t.Fatal("authorized resource denied", err)
	}
	if _, _, err = store.ChannelCLIHistoryResource(ctx, run, "feishu", b.ID, "om_other"); err == nil {
		t.Fatal("guessed resource accepted")
	}
	if _, _, err = store.ChannelCLIHistoryResource(ctx, run, "wecom", b.ID, "om_fixture"); err == nil {
		t.Fatal("cross-provider resource accepted")
	}
	other, _ := sharingConversationRun(t, db, b, refs[2], "chat")
	if _, _, err = store.ChannelCLIHistoryResource(ctx, other, "feishu", b.ID, "om_fixture"); err == nil {
		t.Fatal("cross-input resource accepted")
	}
	if err = api.Delete(ctx, b.WorkspaceID, actor, b.AgentID, policy.ID, policy.Version); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.ChannelCLIHistoryResource(ctx, run, "feishu", b.ID, "om_fixture"); err == nil {
		t.Fatal("revoked resource accepted")
	}
	var queries int
	if err = db.QueryRow(`SELECT count(*) FROM manager_group_history_queries`).Scan(&queries); err != nil || queries != 0 {
		t.Fatal("native history changed KIKO query budget", queries, err)
	}
}

func TestNativeCLIHistoryExactlyCurrentDirectConversation(t *testing.T) {
	api, b, _, refs := sharingFixture(t)
	db := api.Store.(*GroupSharingStore).DB
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"all"}' WHERE id=$1`, b.ID)
	run, input := sharingConversationRun(t, db, b, refs[0], "chat")
	reviewExec(t, db, `UPDATE manager_conversations SET channel_chat_type='direct',external_chat_id='oc_p2p_fixture' WHERE id=(SELECT conversation_id FROM manager_sessions WHERE id=$1)`, run.SessionID)
	var human string
	if err := db.QueryRow(`SELECT p.external_user_id FROM manager_inputs i JOIN manager_channel_principals p ON p.id=i.channel_principal_id WHERE i.id=$1`, input).Scan(&human); err != nil {
		t.Fatal(err)
	}
	if grant, err := store.ChannelCLIHistory(ctx, run, "feishu", b.ID, "oc_p2p_fixture"); err != nil || grant != "" {
		t.Fatal("current private chat denied", grant, err)
	}
	for _, id := range []string{human, "oc_other_dm", refs[0].ExternalID} {
		if _, err := store.ChannelCLIHistory(ctx, run, "feishu", b.ID, id); err == nil {
			t.Fatal("unrelated chat ID accepted", id)
		}
	}
	if err := store.ChannelCLIHistoryEvidence(ctx, run, "feishu", b.ID, "oc_p2p_fixture", "", []string{"om_private"}); err != nil {
		t.Fatal(err)
	}
	secondStore := &managerrepo.Store{DB: db}
	if _, _, err := secondStore.ChannelCLIHistoryResource(ctx, run, "feishu", b.ID, "om_private"); err != nil {
		t.Fatal("evidence failed across backend store instance", err)
	}
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, input)
	if _, _, err := store.ChannelCLIHistoryResource(ctx, run, "feishu", b.ID, "om_private"); err == nil {
		t.Fatal("ended input evidence allowed")
	}
	var remaining int
	if err := db.QueryRow(`SELECT count(*) FROM manager_channel_cli_history_resources WHERE input_id=$1`, input).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal("ended input evidence retained", remaining, err)
	}
}

func TestNativeWecomCLIHistoryRequiresVerifiedCurrentMapping(t *testing.T) {
	db, _, b, actor := wecomContactFixture(t)
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"all"}' WHERE id=$1`, b.ID)
	run, input := sharingConversationRun(t, db, b, service.SelectionRef{ExternalID: "group-fixture"}, "chat")
	reviewExec(t, db, `UPDATE manager_conversations SET channel_chat_type='direct',external_chat_id='direct-callback-A' WHERE id=(SELECT conversation_id FROM manager_sessions WHERE id=$1)`, run.SessionID)
	reviewExec(t, db, `UPDATE manager_channel_principals SET provider='wecom',external_user_id='callback-A' WHERE id=(SELECT channel_principal_id FROM manager_inputs WHERE id=$1)`, input)
	if _, err := store.ChannelCLIHistory(ctx, run, "wecom", b.ID, "search-A"); err == nil {
		t.Fatal("unverified mapping accepted")
	}
	verified := service.NewID()
	reviewExec(t, db, `INSERT INTO platform_wecom_verifications(id,binding_id,identity_epoch,connection_generation,search_user_id,created_by,code_hash,code_ciphertext,status,callback_user_id,expires_at) VALUES($1,$2,$3,$4,'search-A',$5,$1::uuid::text,''::bytea,'verified','callback-A',now())`, verified, b.ID, b.IdentityEpoch, b.Generation, actor)
	reviewExec(t, db, `INSERT INTO platform_wecom_identity_mappings(binding_id,identity_epoch,connection_generation,search_user_id,callback_user_id,verification_id) VALUES($1,$2,$3,'search-A','callback-A',$4)`, b.ID, b.IdentityEpoch, b.Generation, verified)
	if grant, err := store.ChannelCLIHistory(ctx, run, "wecom", b.ID, "search-A"); err != nil || grant != "" {
		t.Fatal("verified current mapping denied", grant, err)
	}
	if _, err := store.ChannelCLIHistory(ctx, run, "wecom", b.ID, "callback-A"); err == nil {
		t.Fatal("callback identity accepted as CLI chat ID")
	}
	if _, err := store.ChannelCLIHistory(ctx, run, "wecom", b.ID, "search-B"); err == nil {
		t.Fatal("other contact accessible")
	}
	if err := store.ChannelCLIHistoryEvidence(ctx, run, "wecom", b.ID, "search-A", "", []string{"media:fresh"}); err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `DELETE FROM platform_wecom_identity_mappings WHERE binding_id=$1`, b.ID)
	if _, _, err := store.ChannelCLIHistoryResource(ctx, run, "wecom", b.ID, "media:fresh"); err == nil {
		t.Fatal("revoked mapping accepted")
	}
}

func TestNativeWecomCLIGroupAndFreshMediaIDs(t *testing.T) {
	db, _, b, _ := wecomContactFixture(t)
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	reviewExec(t, db, `UPDATE platform_agents SET group_sharing_mode='isolated' WHERE id=$1`, b.AgentID)
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"all"}' WHERE id=$1`, b.ID)
	reviewExec(t, db, `INSERT INTO platform_channel_observed_chats(binding_id,identity_epoch,external_tenant_id,external_chat_id) VALUES($1,$2,$3,'group-fixture'),($1,$2,$3,'other-fixture')`, b.ID, b.IdentityEpoch, b.TenantID)
	run, input := sharingConversationRun(t, db, b, service.SelectionRef{ExternalID: "group-fixture"}, "chat")
	reviewExec(t, db, `UPDATE manager_channel_principals SET provider='wecom' WHERE id=(SELECT channel_principal_id FROM manager_inputs WHERE id=$1)`, input)
	if _, err := store.ChannelCLIHistory(ctx, run, "wecom", b.ID, "other-fixture"); err == nil {
		t.Fatal("other group readable")
	}
	grant, err := store.ChannelCLIHistory(ctx, run, "wecom", b.ID, "group-fixture")
	if err != nil || grant == "" {
		t.Fatal("current group denied", grant, err)
	}
	if err = store.ChannelCLIHistoryEvidence(ctx, run, "wecom", b.ID, "group-fixture", grant, []string{"media:fresh-first"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.ChannelCLIHistoryResource(ctx, run, "wecom", b.ID, "media:fresh-first"); err != nil {
		t.Fatal(err)
	}
	if err = store.ChannelCLIOfficeEvidence(ctx, run, b.ID, "/mail/get", []string{"media:mail-attachment", "poll:office-job"}); err != nil {
		t.Fatal(err)
	}
	if origin, e := store.ChannelCLIOfficeResource(ctx, run, b.ID, "media:mail-attachment"); e != nil || origin != "/mail/get" {
		t.Fatal("ordinary media denied", origin, e)
	}
	if _, _, e := store.ChannelCLIHistoryResource(ctx, run, "wecom", b.ID, "media:mail-attachment"); e == nil {
		t.Fatal("office media proof authorized history-specific download")
	}
	if _, e := store.ChannelCLIOfficeResource(ctx, run, b.ID, "media:other"); e == nil {
		t.Fatal("arbitrary media accepted")
	}

	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, input)
	restarted := run
	nextInput, nextTurn := service.NewID(), service.NewID()
	restarted.InputID = nextInput
	reviewExec(t, db, `UPDATE manager_turns SET status='completed',finished_at=now() WHERE input_id=$1`, input)
	reviewExec(t, db, `INSERT INTO manager_inputs(id,workspace_id,session_id,channel_principal_id,channel_generation,admission_epoch,seq,text) SELECT $2,workspace_id,session_id,channel_principal_id,channel_generation,admission_epoch,2,'next input' FROM manager_inputs WHERE id=$1`, input, nextInput)
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status) VALUES($1,$2,$3,$4,2,$5,1,'running')`, nextTurn, b.WorkspaceID, run.SessionID, nextInput, run.AssignmentID)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=$2 WHERE id=$1`, run.SessionID, nextTurn)
	reviewExec(t, db, `UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, nextInput, nextTurn)
	if _, _, err = store.ChannelCLIHistoryResource(ctx, restarted, "wecom", b.ID, "media:fresh-first"); err == nil {
		t.Fatal("next turn reused old media evidence")
	}
	nextGrant, err := store.ChannelCLIHistory(ctx, restarted, "wecom", b.ID, "group-fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err = store.ChannelCLIHistoryEvidence(ctx, restarted, "wecom", b.ID, "group-fixture", nextGrant, []string{"media:fresh-next"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.ChannelCLIHistoryResource(ctx, restarted, "wecom", b.ID, "media:fresh-next"); err != nil {
		t.Fatal(err)
	}
}

func TestNativeFeishuCurrentQuotedMessageLookupIsNotAttachmentEvidence(t *testing.T) {
	api, b, _, refs := sharingFixture(t)
	db := api.Store.(*GroupSharingStore).DB
	ctx := context.Background()
	store := &managerrepo.Store{DB: db}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access='{"mode":"all"}' WHERE id=$1`, b.ID)
	run, input := sharingConversationRun(t, db, b, refs[0], "chat")
	reviewExec(t, db, `INSERT INTO manager_channel_inbox(id,binding_id,connection_generation,identity_epoch,config_revision,rules_version,provider_event_id,provider_message_id,fingerprint,principal_id,conversation_id,external_tenant_id,external_chat_id,chat_type,sender_id,text,message_type,status,input_id,message_metadata)
 SELECT $1,b.id,b.connection_generation,b.identity_epoch,b.config_revision,b.rules_version,'current-event','om_current','fixture',i.channel_principal_id,c.id,b.external_tenant_id,c.external_chat_id,c.channel_chat_type,p.external_user_id,'引用','text','accepted',i.id,'{"quote":{"message_id":"om_parent"}}'
 FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id JOIN manager_conversations c ON c.id=s.conversation_id JOIN manager_channel_principals p ON p.id=i.channel_principal_id JOIN platform_channel_bindings b ON b.id=c.channel_binding_id WHERE i.id=$2`, service.NewID(), input)
	chat, grant, err := store.ChannelCLIQuotedMessage(ctx, run, b.ID, "om_parent")
	if err != nil || chat != refs[0].ExternalID || grant == "" {
		t.Fatal(chat, grant, err)
	}
	for _, unrelated := range []string{"om_unrelated", "om_root"} {
		if _, _, err = store.ChannelCLIQuotedMessage(ctx, run, b.ID, unrelated); err == nil {
			t.Fatal("unquoted root or unrelated message allowed")
		}
	}
	if _, _, err = store.ChannelCLIHistoryResource(ctx, run, "feishu", b.ID, "om_parent"); err == nil {
		t.Fatal("quote-only evidence allowed raw attachment")
	}
	if _, _, err = store.ChannelCLIQuoteAttachment(ctx, run, b.ID, "om_parent"); err == nil {
		t.Fatal("quote allowed download before verified provider message")
	}
	// The controller must verify exact provider chat and message before issuing
	// this separate attachment-only proof.
	if err = store.ChannelCLIQuoteEvidence(ctx, run, b.ID, "om_parent"); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.ChannelCLIQuoteAttachment(ctx, run, b.ID, "om_parent"); err != nil {
		t.Fatal(err)
	}
	for _, resource := range []string{"om_parent", "om_root", "thread:fixture"} {
		if _, _, err = store.ChannelCLIHistoryResource(ctx, run, "feishu", b.ID, resource); err == nil {
			t.Fatal("quote proof upgraded into general history", resource)
		}
	}
	if _, _, err = store.ChannelCLIQuoteAttachment(ctx, run, b.ID, "om_root"); err == nil {
		t.Fatal("root attachment gained quote authority")
	}
	if _, _, err = store.ChannelCLIQuotedMessage(ctx, run, b.ID, "om_parent"); err != nil {
		t.Fatal("repeat lookup lost scoped authority", err)
	}
	// An ordinary, independently authorized history query still grants the
	// general resource proof exactly as before, including this parent.
	if err = store.ChannelCLIHistoryEvidence(ctx, run, "feishu", b.ID, chat, grant, []string{"om_parent", "thread:fixture"}); err != nil {
		t.Fatal(err)
	}
	for _, resource := range []string{"om_parent", "thread:fixture"} {
		if _, _, err = store.ChannelCLIHistoryResource(ctx, run, "feishu", b.ID, resource); err != nil {
			t.Fatal(err)
		}
	}
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, input)
	if _, _, err = store.ChannelCLIQuotedMessage(ctx, run, b.ID, "om_parent"); err == nil {
		t.Fatal("ended input reused quote authority")
	}
	if _, _, err = store.ChannelCLIQuoteAttachment(ctx, run, b.ID, "om_parent"); err == nil {
		t.Fatal("ended input reused quote download proof")
	}
}
