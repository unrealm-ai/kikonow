package repository

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	cliserver "github.com/unrealm-ai/kikoteam/backend/cli/server"
	mr "github.com/unrealm-ai/kikoteam/backend/internal/manager/repository"
	manager "github.com/unrealm-ai/kikoteam/backend/internal/manager/service"
	repo "github.com/unrealm-ai/kikoteam/backend/internal/platform/modelproxy/repository"
	mp "github.com/unrealm-ai/kikoteam/backend/internal/platform/modelproxy/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/videogen"
)

func TestVideoGenerationAdmissionAndRecovery(t *testing.T) {
	ctx := t.Context()
	store, _, workspace, actor, employee, trigger, credential := triggerFixture(t)
	db := store.DB
	resources := runtimeCapabilityServices(t, db)
	catalog, err := service.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if err = SyncCatalog(ctx, db, catalog, resources.Skills.Assets); err != nil {
		t.Fatal(err)
	}
	var submissions atomic.Int32
	var unknown atomic.Bool
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			submissions.Add(1)
			if unknown.Load() {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
		}
		if err := json.NewEncoder(w).Encode(map[string]string{"id": "job-test", "status": "failed"}); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	svc := videogen.Service{Store: repo.Store{DB: db}, Secrets: mp.Secrets{Root: []byte("abcdefghijklmnopqrstuvwxyz123456")}, Root: t.TempDir(), HTTP: upstream.Client(), Notify: (&mr.Store{DB: db}).NotifyVideo}
	reviewExec(t, db, "UPDATE platform_accounts SET is_platform_admin=true WHERE id=$1", actor)
	plugin := service.CatalogID("plugin", videogen.Key)
	cipher, err := svc.Secrets.Seal("video-provider", plugin, "test-key")
	if err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, `INSERT INTO platform_video_generation_configs(plugin_id,version,base_url,upstream_model_id,credential_ciphertext,unit_price_units,max_concurrent_generations,workspace_daily_seconds,created_by)VALUES($1,1,$2,'MiniMax-H3',$3,2000000,1,5,$4)`, plugin, upstream.URL, cipher, actor)
	reviewExec(t, db, "UPDATE platform_default_plugin_settings SET enabled=true,version=1,active_config_version=1 WHERE plugin_id=$1", plugin)
	store.SnapshotCapabilities = SnapshotCapabilities
	task, err := signedTrigger(t, store, trigger, credential, manager.TriggerCommand{Version: 1, EventID: "video-scope", Action: "create_task", Description: "generate video"})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := startVideoTestTurn(t, store, workspace, task)
	cfg, _, err := store.HarnessConfig(ctx, id.EngineID, task.SessionID, id.AssignmentID, 1, id.InputID)
	if err != nil {
		t.Fatal(err)
	}
	pins := cfg.Configuration.Capabilities.DefaultPlugins
	if len(pins) != 1 || pins[0].Handler != "video_generation" {
		t.Fatal("missing video pin", pins)
	}
	scope := videogen.Scope{DelegationIdentity: id, Input: id.InputID, Version: pins[0].VersionID}
	args := videogen.Arguments{Prompt: "A single leaf", Ratio: "portrait", Seconds: 4, Key: "original"}
	wantCode := func(callErr error, code string) {
		t.Helper()
		var failure *service.Error
		if !errors.As(callErr, &failure) || failure.Code != code {
			t.Fatalf("want %s, got %v", code, callErr)
		}
	}
	_, err = svc.Run(ctx, scope, args)
	wantCode(err, "payer_binding_required")
	agents := service.AgentService{Store: &AgentStore{DB: db, EnsureKey: svc.Secrets.EnsureKey}}
	if _, err = agents.BindPayer(ctx, workspace, actor, employee, 1); err != nil {
		t.Fatal(err)
	}
	reviewExec(t, db, "UPDATE platform_credit_settings SET signup_bonus_units=1000000 WHERE id=1")
	if err = svc.Transaction(ctx, func(tx *sql.Tx) error { return repo.Signup(ctx, tx, actor) }); err != nil {
		t.Fatal(err)
	}
	first, err := svc.Run(ctx, scope, args)
	if err != nil || first.Status != "queued" {
		t.Fatal(first, err)
	}
	var bound string
	if err := db.QueryRowContext(ctx, "SELECT card_task_id FROM platform_video_generations WHERE id=$1", first.ID).Scan(&bound); err != nil || bound != task.TaskID {
		t.Fatalf("task video without task_id did not bind to its card: %q, %v", bound, err)
	}
	changed := args
	changed.Seconds = 3
	_, err = svc.Run(ctx, scope, changed)
	wantCode(err, "idempotency_conflict")
	another := args
	another.Key = "second"
	_, err = svc.Run(ctx, scope, another)
	wantCode(err, "concurrency_limit_reached")
	version := int64(1)
	limit := 2
	price := "5"
	if _, err = svc.Save(ctx, actor, videogen.Patch{Version: &version, Concurrent: &limit, Price: &price}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.Run(ctx, scope, another)
	wantCode(err, "daily_limit_reached")
	again, err := svc.Run(ctx, scope, args)
	if err != nil || again.ID != first.ID || again.Price != "2.000000" || submissions.Load() != 1 {
		t.Fatal(again, err, submissions.Load())
	}
	// A replacement worker polls the previously saved upstream ID. Failure releases the quota.
	replacement := videogen.Service{Store: svc.Store, Secrets: svc.Secrets, Root: svc.Root, HTTP: upstream.Client(), Notify: (&mr.Store{DB: db}).NotifyVideo}
	if err = replacement.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	again, err = svc.Run(ctx, scope, args)
	if err != nil || again.Status != "failed" || again.Billing != "no_charge" {
		t.Fatal(again, err)
	}
	var allowed bool
	if err = db.QueryRowContext(ctx, "SELECT manager_input_actor_allowed(id) AND manager_input_admission_allowed(id) FROM manager_inputs WHERE video_generation_id=$1", first.ID).Scan(&allowed); err != nil || !allowed {
		t.Fatalf("trigger completion authorization: allowed=%t err=%v", allowed, err)
	}
	unknown.Store(true)
	pending, err := svc.Run(ctx, scope, another)
	if err != nil || pending.Status != "pending_review" {
		t.Fatal(pending, err)
	}
	if _, err = svc.Run(ctx, scope, another); err != nil || submissions.Load() != 2 {
		t.Fatal("unknown request resubmitted", err)
	}
	wantCode(svc.Resolve(ctx, actor, pending.ID, videogen.Resolution{Action: "reconcile", Reason: "No upstream ID"}), "generation_state_conflict")
	reviewExec(t, db, "UPDATE manager_sessions SET stop_revision=stop_revision+1 WHERE id=$1", task.SessionID)
	if err = svc.Resolve(ctx, actor, pending.ID, videogen.Resolution{Action: "close_no_charge", Reason: "Confirmed no recoverable output"}); err != nil {
		t.Fatal(err)
	}
	if err = replacement.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	var notifications, charges int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM manager_inputs WHERE session_id=$1 AND video_generation_id IS NOT NULL", task.SessionID).Scan(&notifications); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM platform_credit_ledger WHERE kind='video_charge'").Scan(&charges); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRowContext(ctx, "SELECT manager_input_actor_allowed(id) OR manager_input_admission_allowed(id) FROM manager_inputs WHERE video_generation_id=$1", first.ID).Scan(&allowed); err != nil || allowed {
		t.Fatalf("stopped trigger completion: allowed=%t err=%v", allowed, err)
	}
	if notifications != 1 || charges != 0 {
		t.Fatalf("notifications=%d, charges=%d", notifications, charges)
	}
	_, err = svc.Run(ctx, scope, args)
	wantCode(err, "capability_forbidden")

	t.Run("CLI returns settled video after its turn exits without a second callback", func(t *testing.T) {
		task, err := signedTrigger(t, store, trigger, credential, manager.TriggerCommand{Version: 1, EventID: "video-cli", Action: "create_task", Description: "generate video using Bash"})
		if err != nil {
			t.Fatal(err)
		}
		id, turn := startVideoTestTurn(t, store, workspace, task)
		store.RuntimeRoot = svc.Root
		store.WorkAssets = resources.Skills.Assets.(manager.WorkAssets)
		svc.Notify = store.NotifyVideo
		verifyWaitingVideoCLI(t, store, svc, id, turn, task.TaskID)
	})
}

func startVideoTestTurn(t *testing.T, store *mr.Store, workspace string, task manager.TriggerReceipt) (manager.DelegationIdentity, string) {
	t.Helper()
	id := manager.DelegationIdentity{SessionID: task.SessionID, InputID: task.InputID, EngineID: service.NewID(), AssignmentID: service.NewID(), Generation: 1}
	if err := store.RegisterEngine(t.Context(), manager.Engine{ID: id.EngineID, HostID: "video-scope", Endpoint: "http://127.0.0.1:1", Capacity: 1}); err != nil {
		t.Fatal(err)
	}
	turn := service.NewID()
	reviewExec(t, store.DB, "INSERT INTO manager_turns(id,workspace_id,session_id,input_id,turn_no,assignment_id,generation,status)VALUES($1,$2,$3,$4,1,$5,1,'running')", turn, workspace, task.SessionID, task.InputID, id.AssignmentID)
	reviewExec(t, store.DB, "UPDATE manager_inputs SET status='started',turn_id=$2 WHERE id=$1", task.InputID, turn)
	reviewExec(t, store.DB, "UPDATE manager_sessions SET active_turn_id=$2,engine_id=$3,assignment_id=$4,generation=1 WHERE id=$1", task.SessionID, turn, id.EngineID, id.AssignmentID)
	return id, turn
}

func verifyWaitingVideoCLI(t *testing.T, store *mr.Store, svc videogen.Service, id manager.DelegationIdentity, turn, task string) {
	t.Helper()
	clip := videoSample(t, "1344x768", 1)
	var submits atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/clip" {
			if _, err := w.Write(clip); err != nil {
				t.Error(err)
			}
			return
		}
		out := map[string]string{"id": "clip", "status": "completed", "url": "https://" + r.Host + "/clip"}
		if r.Method == http.MethodPost {
			submits.Add(1)
			out["status"] = "queued"
		}
		if err := json.NewEncoder(w).Encode(out); err != nil {
			t.Error(err)
		}
	}))
	defer provider.Close()
	reviewExec(t, store.DB, "UPDATE platform_video_generation_configs SET base_url=$1 WHERE plugin_id=$2", provider.URL, service.CatalogID("plugin", videogen.Key))
	svc.HTTP = provider.Client()
	const secret = "test-secret-for-video-cli-longer-than-32"
	mux := http.NewServeMux()
	(&cliserver.Server{Secret: secret, Engines: store, Videos: &svc}).Routes(mux)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	req := httptest.NewRequestWithContext(ctx, "POST", "/api/internal/v1/kiko-cli/media/video", bytes.NewBufferString(`{"prompt":"A green frame","seconds":1,"request_key":"cli-video"}`))
	req.Header.Set("Authorization", "Bearer "+cliserver.EncodeGrant(secret, cliserver.Grant{
		Identity: id, Scopes: []string{cliserver.ScopeVideo}, Mode: "task", Until: time.Now().Add(time.Minute).Unix(),
	}))
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		resp := httptest.NewRecorder()
		mux.ServeHTTP(resp, req)
		done <- resp
	}()
	for {
		var queued bool
		if err := store.DB.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM platform_video_generations WHERE input_id=$1 AND status='queued')", id.InputID).Scan(&queued); err != nil {
			t.Fatal(err)
		}
		if queued {
			break
		}
		select {
		case resp := <-done:
			t.Fatalf("CLI returned before generation was queued: %d %s", resp.Code, resp.Body)
		case <-time.After(25 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	reviewExec(t, store.DB, "UPDATE manager_turns SET status='completed',finished_at=now() WHERE id=$1", turn)
	reviewExec(t, store.DB, "UPDATE manager_inputs SET status='processed' WHERE id=$1", id.InputID)
	reviewExec(t, store.DB, "UPDATE manager_sessions SET active_turn_id=NULL WHERE id=$1", id.SessionID)
	if err := svc.Reconcile(ctx); err != nil {
		t.Fatal(err)
	}
	var result videogen.Result
	select {
	case resp := <-done:
		if err := json.Unmarshal(resp.Body.Bytes(), &result); err != nil || resp.Code != http.StatusOK || result.Status != "ready" || result.Billing != "settled" || result.Path != "outputs/videos/"+result.ID+".mp4" {
			t.Fatalf("unexpected CLI result: %d %s, %v", resp.Code, resp.Body, err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	var charges, callbacks, artifacts int
	err := store.DB.QueryRowContext(ctx, `SELECT
 (SELECT count(*) FROM platform_credit_ledger WHERE video_generation_id=$1),
 (SELECT count(*) FROM manager_inputs WHERE video_generation_id=$1),
 (SELECT count(*) FROM manager_task_card_artifacts ca JOIN manager_task_artifacts a ON a.id=ca.artifact_id WHERE ca.task_id=$2 AND a.path=$3)`,
		result.ID, task, result.Path).Scan(&charges, &callbacks, &artifacts)
	if err != nil || charges != 1 || callbacks != 0 || artifacts != 1 || submits.Load() != 1 {
		t.Fatalf("charges=%d callbacks=%d artifacts=%d submits=%d err=%v", charges, callbacks, artifacts, submits.Load(), err)
	}
}
