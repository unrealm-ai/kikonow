package repository

import (
	"testing"

	manager "github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func TestBashCompletionChannelReplyStaysOnOriginalInbox(t *testing.T) {
	db, m, store, workspace, _, _, binding := channelManagerFixture(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	first, err := store.ReceiveChannel(ctx, inboundFixture(binding, "bash-first", "sample-sender"))
	must(err)
	must(store.ProcessChannelInbox(ctx, m))
	var session, input string
	must(db.QueryRowContext(ctx, `SELECT i.session_id,i.id FROM manager_inputs i JOIN manager_channel_inbox n ON n.input_id=i.id WHERE n.id=$1`, first.ID).Scan(&session, &input))
	work, origin := startHistoryTestTask(t, store, workspace, session, input)
	reviewExec(t, db, `UPDATE manager_turns SET status='completed',finished_at=now() WHERE id=$1`, origin)
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, input)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=NULL,last_turn_no=1 WHERE id=$1`, session)

	latest, err := store.ReceiveChannel(ctx, inboundFixture(binding, "bash-later", "sample-sender"))
	must(err)
	must(store.ProcessChannelInbox(ctx, m))

	code := 0
	p := manager.ProcessCompletion{ProcessID: manager.NewID(), OriginTurnID: origin, Outcome: "succeeded", ExitCode: &code}
	batch := manager.ProcessCompletionBatch{EngineID: work.EngineID, AssignmentID: work.AssignmentID, Generation: work.Generation, Completions: []manager.ProcessCompletion{p}}
	receipts, err := store.AcceptProcessCompletions(ctx, session, batch)
	must(err)
	if len(receipts) != 1 || receipts[0] != p.ProcessID {
		t.Fatalf("unexpected receipt %v", receipts)
	}
	must(store.ReconcileProcessCompletions(ctx))

	var continuation string
	must(db.QueryRowContext(ctx, `SELECT id FROM manager_inputs WHERE process_completion_id=$1`, p.ProcessID).Scan(&continuation))
	turn, artifact := manager.NewID(), manager.NewID()
	reviewExec(t, db, `INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status)
 VALUES($1,$2,$3,$4,2,$5,1,'running')`, turn, workspace, session, continuation, work.AssignmentID)
	reviewExec(t, db, `UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1`, continuation, turn)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=$2,last_turn_no=2 WHERE id=$1`, session, turn)
	reviewExec(t, db, `INSERT INTO manager_task_artifacts(id,turn_id,path,name,media_type,version,size_bytes)
 VALUES($1,$2,'outputs/kiko.txt','kiko.txt','text/plain',repeat('b',64),10)`, artifact, turn)
	identity := work.DelegationIdentity
	identity.InputID = continuation
	scope, err := store.DelegationSource(ctx, identity)
	must(err)
	_, err = store.AttachReplyFiles(ctx, scope, []manager.FileRef{{Kind: manager.FileArtifact, ID: artifact}})
	must(err)
	reviewExec(t, db, `UPDATE manager_turns SET status='completed',result_summary='成片已验过。',finished_at=now() WHERE id=$1`, turn)
	reviewExec(t, db, `UPDATE manager_inputs SET status='processed',finished_at=now() WHERE id=$1`, continuation)
	reviewExec(t, db, `UPDATE manager_sessions SET active_turn_id=NULL WHERE id=$1`, session)

	// Legacy accepted inputs from another conversation must not become
	// authorization candidates merely because they share the binding. Seed
	// representative historical rows without chat admission snapshots.
	history, err := store.ReceiveChannel(ctx, inboundFixture(binding, "bash-history", "historical-sender"))
	must(err)
	must(store.ProcessChannelInbox(ctx, m))
	reviewExec(t, db, `WITH history_inputs AS (
 INSERT INTO manager_inputs(id,workspace_id,session_id,admission_epoch,seq,text,status,finished_at,created_at,channel_principal_id,channel_generation)
 SELECT gen_random_uuid(),i.workspace_id,i.session_id,i.admission_epoch,i.seq+k,'Historical message','processed',
 now()-interval '1 day',now()-interval '1 day',i.channel_principal_id,i.channel_generation
 FROM manager_channel_inbox n JOIN manager_inputs i ON i.id=n.input_id
 CROSS JOIN generate_series(1,128) k WHERE n.id=$1 RETURNING id,seq
 )
 INSERT INTO manager_channel_inbox(id,binding_id,connection_generation,identity_epoch,config_revision,rules_version,
 provider_event_id,provider_message_id,fingerprint,principal_id,conversation_id,external_tenant_id,external_chat_id,
 chat_type,sender_id,text,message_type,status,input_id,created_at,updated_at)
 SELECT gen_random_uuid(),n.binding_id,n.connection_generation,n.identity_epoch,n.config_revision,n.rules_version,
 'legacy-event-'||i.seq,'legacy-message-'||i.seq,'legacy-fingerprint-'||i.seq,n.principal_id,n.conversation_id,
 n.external_tenant_id,n.external_chat_id,n.chat_type,n.sender_id,n.text,n.message_type,'accepted',i.id,
 now()-interval '1 day',now()-interval '1 day'
 FROM manager_channel_inbox n CROSS JOIN history_inputs i WHERE n.id=$1`, history.ID)
	reviewExec(t, db, `UPDATE manager_sessions s SET last_input_seq=(SELECT max(i.seq) FROM manager_inputs i WHERE i.session_id=s.id)
 WHERE s.id=(SELECT i.session_id FROM manager_channel_inbox n JOIN manager_inputs i ON i.id=n.input_id WHERE n.id=$1)`, history.ID)

	// Retain the real authorization predicates after filtering: revoking the
	// originating actor before materialization must suppress this reply.
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access=access||'{"deny_ids":["sample-sender"]}' WHERE id=$1`, binding)
	must(store.MaterializeSecondaryChannelReplies(ctx))
	var denied int
	must(db.QueryRowContext(ctx, `SELECT count(*) FROM manager_channel_deliveries WHERE kind='process_reply:'||$1::text`, turn).Scan(&denied))
	if denied != 0 {
		t.Fatal("revoked actor's Bash reply was materialized")
	}
	reviewExec(t, db, `UPDATE platform_channel_bindings SET access=access||'{"deny_ids":[]}' WHERE id=$1`, binding)

	// Use the same secondary lane as production; only the live candidate
	// should require the expensive authorization checks.
	must(store.MaterializeSecondaryChannelReplies(ctx))
	// A subsequent full sweep must not duplicate the already queued reply.
	must(store.MaterializeChannelReplies(ctx))
	var anchored, wronglyRouted int
	must(db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE inbox_id=$1),count(*) FILTER (WHERE inbox_id=$2)
 FROM manager_channel_deliveries WHERE kind='process_reply:'||$3::text OR kind='artifact:'||$3::text||':'||$4::text`, first.ID, latest.ID, turn, artifact).Scan(&anchored, &wronglyRouted))
	if anchored != 2 || wronglyRouted != 0 {
		t.Fatalf("expected one text and artifact on original inbox only, got %d original, %d latest", anchored, wronglyRouted)
	}

	// A stop after materialization but before authorization still fences both
	// later sends, without treating the original inbox identity as fresh input.
	reviewExec(t, db, `UPDATE manager_sessions SET stop_input_seq=last_input_seq,stop_revision=1,applied_stop_revision=1 WHERE id=$1`, session)
	for _, kind := range []string{"process_reply:" + turn, "artifact:" + turn + ":" + artifact} {
		var id string
		lease := manager.NewID()
		must(db.QueryRowContext(ctx, `UPDATE manager_channel_deliveries SET status='leased',lease_token=$2,lease_until=now()+interval '45 seconds'
 WHERE kind=$1 RETURNING id`, kind, lease).Scan(&id))
		_, err := store.AuthorizeChannelDelivery(ctx, id, lease)
		assertChannelError(t, err, "access_revoked")
	}
}
