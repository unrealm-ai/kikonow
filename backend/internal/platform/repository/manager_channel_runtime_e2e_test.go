package repository

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	managerrepo "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func resolveFeishuNotificationGroup(t *testing.T, ctx context.Context, store *managerrepo.Store, binding service.ChannelBinding, actor, group string) string {
	t.Helper()
	page, err := (&ChannelGroupCache{DB: store.DB}).PublishGroups(ctx, binding, actor, service.ChannelGroupPage{
		Items: []service.ChannelGroupItem{{ID: group, Name: "Runtime fixture group"}},
	})
	if err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	target, err := store.ResolveTriggerGroupCandidate(ctx, binding.WorkspaceID, actor, binding.AgentID, manager.TriggerGroupResolve{
		Provider: "feishu", CandidateID: page.Items[0].ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return target.ConversationID
}

func runtimeChannelAcceptance(t *testing.T, ctx context.Context, store *managerrepo.Store, svc *manager.Service, w, agent, backend, hubToken, notificationOwner string, wait func(func() bool)) {
	t.Helper()
	db := store.DB
	binding := manager.NewID()
	if _, e := db.ExecContext(ctx, `INSERT INTO platform_channel_bindings(id,workspace_id,agent_id,provider,connection_generation,rules_version,config_revision,enabled,app_id,external_tenant_id,credential_ciphertext,trigger,history,access) VALUES($1,$2,$3,'feishu',1,1,1,true,'cli_e2e','tenant',decode('00','hex'),'{"mention":true,"keywords":[],"regexes":[]}','{"enabled":true,"limit":100}','{"mode":"all","allow_ids":[],"deny_ids":[]}')`, binding, w, agent); e != nil {
		t.Fatal(e)
	}
	const group = "e2e-group"
	var systemConversation string
	if notificationOwner != "" {
		systemConversation = resolveFeishuNotificationGroup(t, ctx, store, service.ChannelBinding{
			ID: binding, WorkspaceID: w, AgentID: agent, AppID: "cli_e2e", TenantID: "tenant", IdentityEpoch: 1, Generation: 1, Revision: 1,
		}, notificationOwner, group)
		if _, err := db.ExecContext(ctx, `UPDATE platform_members SET status='disabled' WHERE workspace_id=$1 AND user_id=$2`, w, notificationOwner); err != nil {
			t.Fatal(err)
		}
	}
	post := func(path string, value, out any) {
		t.Helper()
		data, e := json.Marshal(value)
		if e != nil {
			t.Fatal(e)
		}
		r, e := http.NewRequestWithContext(ctx, "POST", backend+path, bytes.NewReader(data))
		if e != nil {
			t.Fatal(e)
		}
		r.Header.Set("Authorization", "Bearer "+hubToken)
		if path == "/api/internal/v1/channel-deliveries/claim" {
			r.Header.Set("X-Kiko-Delivery-Markdown", "1")
		}
		r.Header.Set("Content-Type", "application/json")
		resp, e := http.DefaultClient.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close() //nolint:errcheck // JSON decoding reports read errors.
		if resp.StatusCode != 200 {
			var failure any
			if decodeErr := json.NewDecoder(resp.Body).Decode(&failure); decodeErr != nil {
				failure = "unreadable error response"
			}
			t.Fatalf("%s returned %d: %v", path, resp.StatusCode, failure)
		}
		if out != nil {
			if e = json.NewDecoder(resp.Body).Decode(out); e != nil {
				t.Fatal(e)
			}
		}
	}
	incoming := inboundFixture(binding, "e2e-trigger-1", "open-independent")
	incoming.ChatType = "group"
	incoming.ExternalChatID = group
	incoming.BotMentioned = true
	incoming.CreatedAtMS = 1000
	incoming.Text = "channel first message"
	var receipt manager.ChannelReceipt
	post("/api/internal/v1/channel-inbox", incoming, &receipt)
	if e := store.ProcessChannelInbox(ctx, svc); e != nil {
		t.Fatal(e)
	}
	var jobs struct {
		Items []manager.ChannelHistoryJob `json:"items"`
	}
	post("/api/internal/v1/channel-history/claim", map[string]int{"limit": 1}, &jobs)
	if len(jobs.Items) != 1 {
		t.Fatal(jobs)
	}
	job := jobs.Items[0]
	post("/api/internal/v1/channel-history/"+job.ID+"/authorize", map[string]string{"lease_token": job.LeaseToken}, &job)
	post("/api/internal/v1/channel-history/"+job.ID+"/complete", manager.ChannelHistoryCompletion{LeaseToken: job.LeaseToken, Snapshot: manager.ChannelHistorySnapshot{Status: "complete", Items: []manager.ChannelHistoryItem{}}}, nil)
	if e := store.ProcessChannelInbox(ctx, svc); e != nil {
		t.Fatal(e)
	}
	wait(func() bool {
		var state, status string
		e := db.QueryRowContext(ctx, `SELECT COALESCE(i.context_state,''),COALESCE(t.status,'') FROM manager_channel_inbox n JOIN manager_inputs i ON i.id=n.input_id LEFT JOIN manager_turns t ON t.id=i.turn_id WHERE n.id=$1`, receipt.ID).Scan(&state, &status)
		return e == nil && state == "committed" && status == "completed"
	})
	if systemConversation != "" {
		var claimedBySender bool
		if err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM manager_channel_inbox n
 JOIN manager_inputs i ON i.id=n.input_id JOIN manager_turns t ON t.id=i.turn_id AND t.input_id=i.id
 JOIN manager_channel_principals p ON p.id=i.channel_principal_id AND p.binding_id=n.binding_id
 JOIN manager_sessions s ON s.id=i.session_id JOIN manager_conversations c ON c.id=s.conversation_id
 JOIN manager_session_events e ON e.session_id=s.id AND e.event->>'turn_id'=t.id::text
 WHERE n.id=$1 AND c.id=$2 AND c.system_owned AND c.channel_created_by IS NULL
   AND p.external_user_id=$3 AND i.submitted_by IS NULL AND e.event->>'type'='input.updated'
   AND e.event->>'principal_type'='channel' AND e.event->>'channel_principal_id'=p.id::text)`,
			receipt.ID, systemConversation, incoming.SenderID).Scan(&claimedBySender); err != nil || !claimedBySender {
			t.Fatal("Engine must claim the human sender's input in the system-owned conversation", err)
		}
	}
	if e := store.MaterializeChannelReplies(ctx); e != nil {
		t.Fatal(e)
	}
	var deliveries struct {
		Items []manager.ChannelDelivery `json:"items"`
	}
	post("/api/internal/v1/channel-deliveries/claim", map[string]int{"limit": 5}, &deliveries)
	if len(deliveries.Items) != 1 {
		t.Fatal(deliveries)
	}
	delivery := deliveries.Items[0]
	post("/api/internal/v1/channel-deliveries/"+delivery.ID+"/authorize", map[string]string{"lease_token": delivery.LeaseToken}, &delivery)
	if !delivery.Allowed || delivery.ChatID != group || delivery.Format != "markdown" || !strings.Contains(delivery.Text, "reply:") {
		t.Fatal(delivery)
	}
	post("/api/internal/v1/channel-deliveries/"+delivery.ID+"/complete", manager.DeliveryCompletion{LeaseToken: delivery.LeaseToken, Status: "sent", TargetDigest: delivery.TargetDigest, EvidenceType: "send_response", EvidenceID: "mock-provider-sent", ProviderMessageID: "mock-provider-sent"}, nil)
	// A second trigger uses the native-committed first trigger, excluding it.
	incoming.ProviderEventID = "e2e-trigger-2"
	incoming.ProviderMessageID = "e2e-trigger-2"
	incoming.CreatedAtMS = 2000
	incoming.Text = "channel next message"
	post("/api/internal/v1/channel-inbox", incoming, &receipt)
	if e := store.ProcessChannelInbox(ctx, svc); e != nil {
		t.Fatal(e)
	}
	jobs.Items = nil
	post("/api/internal/v1/channel-history/claim", map[string]int{"limit": 1}, &jobs)
	if len(jobs.Items) != 1 || jobs.Items[0].PreviousTriggerMessageID != "e2e-trigger-1" {
		t.Fatal("native receipt not reflected", jobs)
	}
	job = jobs.Items[0]
	post("/api/internal/v1/channel-history/"+job.ID+"/complete", manager.ChannelHistoryCompletion{LeaseToken: job.LeaseToken, Snapshot: manager.ChannelHistorySnapshot{Status: "complete", Items: []manager.ChannelHistoryItem{{MessageID: "between", SenderID: "other", SenderType: "user", MessageType: "text", Text: "quoted interval", CreatedAtMS: 1500}}}}, nil)
	if e := store.ProcessChannelInbox(ctx, svc); e != nil {
		t.Fatal(e)
	}
	wait(func() bool {
		var state, status string
		e := db.QueryRowContext(ctx, `SELECT COALESCE(i.context_state,''),COALESCE(t.status,'') FROM manager_channel_inbox n JOIN manager_inputs i ON i.id=n.input_id LEFT JOIN manager_turns t ON t.id=i.turn_id WHERE n.id=$1`, receipt.ID).Scan(&state, &status)
		return e == nil && state == "committed" && status == "completed"
	})
}
