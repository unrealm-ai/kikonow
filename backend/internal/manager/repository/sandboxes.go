package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

// The membership predicate is shared by enumeration, reclaim and restart. A
// standalone task must never acquire its sibling task's runtime or sessions
// unless explicitly bound via an active manager_sandbox_attachments lease.
const sandboxMembers = `(s.conversation_id=b.conversation_id OR s.id=b.session_id OR EXISTS(SELECT 1 FROM manager_sandbox_attachments att WHERE att.sandbox_id=b.id AND att.session_id=s.id AND att.state='active'))`
const sandboxUnsettled = `(s.engine_id IS NOT NULL OR s.active_turn_id IS NOT NULL OR COALESCE(s.background_process_count,1)<>0 OR s.block_reason IS NOT NULL OR s.stop_revision<>s.applied_stop_revision)`
const sandboxLifecycle = `CASE WHEN b.pool_managed THEN b.lifecycle WHEN b.conversation_id IS NOT NULL THEN c.lifecycle WHEN p.lifecycle='active' AND owner.card_released_at IS NULL THEN owner.lifecycle ELSE 'archived' END`
const sandboxOwnershipKind = `CASE WHEN b.pool_managed THEN 'workspace' WHEN b.conversation_id IS NOT NULL THEN 'conversation' WHEN b.session_id IS NOT NULL THEN 'session' ELSE 'legacy_task' END`
const sandboxReclaimReady = `(CASE WHEN b.pool_managed THEN (b.lifecycle IN ('archived','destroyed') OR (b.lifecycle_kind='ephemeral' AND NOT EXISTS(SELECT 1 FROM manager_sandbox_attachments a WHERE a.sandbox_id=b.id AND a.state='active'))) ELSE (` + sandboxLifecycle + `)='archived' END)`

var podmanResourceID = regexp.MustCompile("^[a-f0-9]{64}$")

func (s *Store) Sandboxes(ctx context.Context, engine, id string) ([]environment.Descriptor, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT b.id,b.workspace_id,COALESCE(c.agent_id::text,owner.agent_id::text,legacy.agent_id::text,''),`+sandboxOwnershipKind+`,b.lifecycle_kind,b.repo_kind,
 (b.pool_managed AND b.lifecycle_kind='ephemeral' AND (`+sandboxReclaimReady+`)),
 COALESCE(tpl.image_ref,''),COALESCE(tpl.memory_mb,0),COALESCE(tpl.pids_limit,0),COALESCE(tpl.network_policy,''),
 COALESCE(b.conversation_id::text,''),COALESCE(owner.task_space_id::text,legacy.task_space_id::text,''),COALESCE(owner.task_id::text,b.task_id::text,''),COALESCE(b.session_id::text,''),b.task_id IS NOT NULL,b.manager_engine_id,`+sandboxLifecycle+`,b.state,b.sandbox_mode,b.instance_generation,COALESCE(b.provider_instance_id,''),
 `+sandboxReclaimReady+` AND NOT EXISTS(SELECT 1 FROM manager_sessions s WHERE `+sandboxMembers+` AND `+sandboxUnsettled+`),
 COALESCE((SELECT jsonb_agg(jsonb_build_object(
   'chat',s.mode='chat',
   'chat_turn_id',(SELECT t.id FROM manager_turns t JOIN manager_inputs i ON i.id=t.input_id WHERE t.id=s.active_turn_id AND t.status='running' AND t.assignment_id=s.assignment_id AND t.generation=s.generation AND s.stop_revision=s.applied_stop_revision AND `+cardChatExecutionInput+`),
   'session_id',s.id,
   'agent_id',s.agent_id::text,
   'access_mode',COALESCE(att.access_mode,''),
   'disable_bash',EXISTS(SELECT 1 FROM manager_step_capability_leases l WHERE l.session_id=s.id AND l.state='active' AND l.builtin_profile IN ('rw_no_bash','ro_no_bash')),
   'isolation_mode',COALESCE(att.isolation_mode,''),
   'worktree_rel_path',COALESCE(att.worktree_rel_path,''),
   'worktree_branch',COALESCE(att.worktree_branch,''),
   'write_scopes',COALESCE(to_jsonb(att.write_scopes),'[]'::jsonb),
   'assignment_id',s.assignment_id,
   'generation',s.generation::text,
   'engine_id',s.engine_id,
   'lifecycle',s.lifecycle,
   'conversation_id',COALESCE(s.conversation_id::text,''),
   'task_space_id',COALESCE(s.task_space_id::text,''),
   'task_id',COALESCE(s.task_id::text,'')
 ) ORDER BY s.created_at) FROM manager_sessions s LEFT JOIN manager_sandbox_attachments att ON att.sandbox_id=b.id AND att.session_id=s.id AND att.state='active' WHERE `+sandboxMembers+`),'[]'::jsonb)
 FROM manager_conversation_sandboxes b
 LEFT JOIN manager_sandbox_templates tpl ON tpl.id=b.template_id
 LEFT JOIN manager_conversations c ON c.id=b.conversation_id LEFT JOIN manager_sessions owner ON owner.id=b.session_id LEFT JOIN manager_tasks legacy ON legacy.id=b.task_id LEFT JOIN manager_task_spaces p ON p.id=owner.task_space_id
 WHERE b.manager_engine_id=$1 AND ($2::uuid IS NULL OR b.id=$2) ORDER BY b.created_at,b.id`, engine, nullID(id))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Iteration failures are returned below.
	out := []environment.Descriptor{}
	for rows.Next() {
		var v environment.Descriptor
		var data []byte
		if err = rows.Scan(&v.ID, &v.WorkspaceID, &v.AgentID, &v.OwnershipKind, &v.LifecycleKind, &v.RepoKind, &v.DestroyFiles, &v.ImageRef, &v.MemoryMB, &v.PidsLimit, &v.NetworkPolicy, &v.ConversationID, &v.TaskSpaceID, &v.TaskID, &v.SessionID, &v.LegacyTaskDirectory, &v.EngineID, &v.Lifecycle, &v.State, &v.Mode, &v.Generation, &v.ProviderID, &v.ReclaimAllowed, &data); err != nil {
			return nil, err
		}
		if err = json.Unmarshal(data, &v.Sessions); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) SandboxState(ctx context.Context, engine, id, state string) error {
	return s.ReportEnvironment(ctx, id, environment.Report{EngineID: engine, State: state})
}

func environmentConflict() error {
	return service.Fail("sandbox_unresolved", 409, "环境代次、资源身份或收尾状态不匹配")
}

func (s *Store) resetFailedBoot(ctx context.Context, id string, in environment.Report) error {
	// A never-ready container has no tool windows. Fence its boot token
	// without revoking workers that still need to commit a Turn result.
	if in.Generation < 1 || !podmanResourceID.MatchString(in.ProviderID) {
		return environmentConflict()
	}
	var next int64
	err := s.DB.QueryRowContext(ctx, `UPDATE manager_conversation_sandboxes SET
			instance_generation=instance_generation+1,provider_instance_id=NULL
			WHERE id=$1 AND manager_engine_id=$2 AND instance_generation=$3 AND provider_instance_id=$4
			AND sandbox_mode='podman' AND state='preparing' RETURNING instance_generation`,
		id, in.EngineID, in.Generation, in.ProviderID).Scan(&next)
	if errors.Is(err, sql.ErrNoRows) {
		return environmentConflict()
	}
	return err
}

func validateEnvironmentReport(in *environment.Report, owner, mode, state, providerID string, generation int64, unsettled bool) error {
	if in.Generation == 0 && mode == environment.Process && in.EngineID == owner {
		in.Generation = generation
	}
	if in.Generation != generation || in.EngineID != owner || (in.State == "stopped" && unsettled) {
		return environmentConflict()
	}
	if (state == "stopped" && in.State != "stopped") || (mode == environment.Podman && (state == "unknown" || in.State == "unknown")) {
		return environmentConflict()
	}
	if mode == environment.Podman {
		if in.ProviderID != "" && !podmanResourceID.MatchString(in.ProviderID) {
			return environmentConflict()
		}
		if (in.State == "ready" || in.State == "preparing") && in.ProviderID == "" {
			return environmentConflict()
		}
		if providerID != "" && in.ProviderID != "" && providerID != in.ProviderID {
			return environmentConflict()
		}
		if in.State == "ready" && providerID != in.ProviderID {
			return environmentConflict()
		}
	} else if in.ProviderID != "" {
		return environmentConflict()
	}
	if in.State == "preparing" && state == "ready" {
		in.State = state
	}
	return nil
}

func (s *Store) ReportEnvironment(ctx context.Context, id string, in environment.Report) error {
	if in.State == "start_failed" {
		return s.resetFailedBoot(ctx, id, in)
	}
	if in.State == "lost" {
		n, err := s.releaseLostPodman(ctx, `b.id=$1 AND b.manager_engine_id=$2 AND b.instance_generation=$3`, id, in.EngineID, in.Generation)
		if err == nil && n != 1 {
			return environmentConflict()
		}
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var owner sql.NullString
	var mode, state, providerID, lifecycleKind, lifecycle string
	var generation int64
	var unsettled, poolManaged, hasActiveAttachments bool
	err = tx.QueryRowContext(ctx, `SELECT b.manager_engine_id,b.sandbox_mode,b.instance_generation,b.state,COALESCE(b.provider_instance_id,''),
		b.pool_managed,b.lifecycle_kind,b.lifecycle,
		EXISTS(SELECT 1 FROM manager_sandbox_attachments a WHERE a.sandbox_id=b.id AND a.state='active'),
		EXISTS(SELECT 1 FROM manager_sessions s WHERE `+sandboxMembers+` AND `+sandboxUnsettled+`)
		FROM manager_conversation_sandboxes b WHERE b.id=$1 FOR UPDATE OF b`, id).Scan(&owner, &mode, &generation, &state, &providerID, &poolManaged, &lifecycleKind, &lifecycle, &hasActiveAttachments, &unsettled)
	if errors.Is(err, sql.ErrNoRows) {
		return environmentConflict()
	}
	if err != nil {
		return err
	}
	if !owner.Valid {
		return environmentConflict()
	}
	if err = validateEnvironmentReport(&in, owner.String, mode, state, providerID, generation, unsettled); err != nil {
		return err
	}
	destroyEphemeral := in.State == "stopped" && poolManaged && lifecycleKind == environment.LifecycleEphemeral && (lifecycle != "active" || !hasActiveAttachments)
	if destroyEphemeral {
		_, err = tx.ExecContext(ctx, `UPDATE manager_conversation_sandboxes SET state=$2,provider_instance_id=COALESCE(provider_instance_id,NULLIF($3,'')),lifecycle='destroyed',destroyed_at=COALESCE(destroyed_at,now()) WHERE id=$1`, id, in.State, in.ProviderID)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE manager_conversation_sandboxes SET state=$2,provider_instance_id=COALESCE(provider_instance_id,NULLIF($3,'')) WHERE id=$1`, id, in.State, in.ProviderID)
	}
	if err != nil {
		return err
	}
	return tx.Commit()
}
