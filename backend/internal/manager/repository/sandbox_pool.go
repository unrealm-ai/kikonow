package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"github.com/unrealm-ai/kikonow/contracts/environment"
)

func unmarshalStringSlice(raw []byte) ([]string, error) {
	if len(raw) == 0 {
		return []string{}, nil
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	if out == nil {
		return []string{}, nil
	}
	return out, nil
}

func checkWorkspaceRole(ctx context.Context, tx *sql.Tx, w, actor string, requireAdmin, lock bool) error {
	var role string
	q := `SELECT m.role FROM platform_workspaces w
 JOIN platform_members m ON m.workspace_id=w.id AND m.user_id=$2 AND m.status='active'
 WHERE w.id=$1`
	if lock {
		q += ` FOR SHARE OF w,m`
	}
	err := tx.QueryRowContext(ctx, q, w, actor).Scan(&role)
	if err != nil {
		return visibleError(err)
	}
	if requireAdmin && role != "owner" && role != "admin" {
		return service.Fail("workspace_admin_required", 403, "仅工作区管理员可管理沙箱资源")
	}
	return nil
}

func lockWorkspaceRole(ctx context.Context, tx *sql.Tx, w, actor string, requireAdmin bool) error {
	return checkWorkspaceRole(ctx, tx, w, actor, requireAdmin, true)
}

func (s *Store) ListSandboxTemplates(ctx context.Context, w, actor string) ([]service.SandboxTemplate, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,workspace_id,name,description,image_ref,memory_mb,pids_limit,network_policy,created_by,created_at,updated_at
 FROM manager_sandbox_templates WHERE workspace_id=$1 ORDER BY created_at DESC,id DESC`, w)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.SandboxTemplate{}
	for rows.Next() {
		var item service.SandboxTemplate
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.Name, &item.Description, &item.ImageRef, &item.MemoryMB, &item.PidsLimit, &item.NetworkPolicy, &item.CreatedBy, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out = append(out, item)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (s *Store) CreateSandboxTemplate(ctx context.Context, w, actor string, in service.SandboxTemplateCreate) (service.SandboxTemplate, error) {
	var out service.SandboxTemplate
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return out, err
	}
	id := service.NewID()
	err = tx.QueryRowContext(ctx, `INSERT INTO manager_sandbox_templates(id,workspace_id,name,description,image_ref,memory_mb,pids_limit,network_policy,created_by)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)
 RETURNING id,workspace_id,name,description,image_ref,memory_mb,pids_limit,network_policy,created_by,created_at,updated_at`,
		id, w, in.Name, in.Description, in.ImageRef, in.MemoryMB, in.PidsLimit, in.NetworkPolicy, actor).
		Scan(&out.ID, &out.WorkspaceID, &out.Name, &out.Description, &out.ImageRef, &out.MemoryMB, &out.PidsLimit, &out.NetworkPolicy, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return out, service.Fail("sandbox_template_exists", 409, "同名沙箱模板已存在")
		}
		return out, err
	}
	return out, tx.Commit()
}

func (s *Store) DeleteSandboxTemplate(ctx context.Context, w, actor, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM manager_sandbox_templates WHERE workspace_id=$1 AND id=$2`, w, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.Fail("resource_not_found", 404, "沙箱模板不存在")
	}
	return tx.Commit()
}

const workspaceSandboxSelect = `SELECT b.id,b.workspace_id,b.name,b.pool_managed,` + sandboxOwnershipKind + `,b.lifecycle_kind,b.repo_kind,
 b.template_id,COALESCE(tpl.name,''),b.sandbox_mode,b.state,` + sandboxLifecycle + `,b.keep_alive,b.idle_ttl_seconds,
 b.conversation_id,b.session_id,b.manager_engine_id,b.host_id,
 (SELECT count(*) FROM manager_sandbox_attachments a WHERE a.sandbox_id=b.id AND a.state='active'),
 b.created_by,b.created_at,b.destroyed_at
 FROM manager_conversation_sandboxes b
 LEFT JOIN manager_sandbox_templates tpl ON tpl.id=b.template_id
 LEFT JOIN manager_conversations c ON c.id=b.conversation_id
 LEFT JOIN manager_sessions owner ON owner.id=b.session_id
 LEFT JOIN manager_task_spaces p ON p.id=owner.task_space_id`

func scanWorkspaceSandbox(scan func(...any) error) (service.WorkspaceSandbox, error) {
	var item service.WorkspaceSandbox
	err := scan(&item.ID, &item.WorkspaceID, &item.Name, &item.PoolManaged, &item.OwnershipKind, &item.LifecycleKind, &item.RepoKind,
		&item.TemplateID, &item.TemplateName, &item.SandboxMode, &item.State, &item.Lifecycle, &item.KeepAlive, &item.IdleTTLSeconds,
		&item.ConversationID, &item.SessionID, &item.EngineID, &item.HostID, &item.ActiveAttachments,
		&item.CreatedBy, &item.CreatedAt, &item.DestroyedAt)
	return item, err
}

func loadSandboxAttachments(ctx context.Context, tx *sql.Tx, w, sandboxID string) ([]service.SandboxAttachment, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id,a.workspace_id,a.sandbox_id,a.session_id,a.agent_id,COALESCE(ag.name,''),
 a.access_mode,a.isolation_mode,a.worktree_rel_path,a.worktree_branch,COALESCE(to_jsonb(a.write_scopes),'[]'::jsonb),a.state,a.created_at,a.released_at
 FROM manager_sandbox_attachments a
 LEFT JOIN platform_agents ag ON ag.id=a.agent_id
 WHERE a.workspace_id=$1 AND a.sandbox_id=$2
 ORDER BY (CASE WHEN a.state='active' THEN 0 ELSE 1 END), a.created_at DESC, a.id DESC LIMIT 100`, w, sandboxID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.SandboxAttachment{}
	for rows.Next() {
		var item service.SandboxAttachment
		var rawScopes []byte
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.SandboxID, &item.SessionID, &item.AgentID, &item.AgentName,
			&item.AccessMode, &item.IsolationMode, &item.WorktreeRelPath, &item.WorktreeBranch, &rawScopes, &item.State, &item.CreatedAt, &item.ReleasedAt); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		item.WriteScopes, err = unmarshalStringSlice(rawScopes)
		if err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out = append(out, item)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (s *Store) ListWorkspaceSandboxes(ctx context.Context, w, actor string, includeSessionOwned bool) ([]service.WorkspaceSandbox, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
		return nil, err
	}
	filter := `b.pool_managed`
	if includeSessionOwned {
		filter = `true`
	}
	rows, err := tx.QueryContext(ctx, workspaceSandboxSelect+` WHERE b.workspace_id=$1 AND (`+filter+`) ORDER BY b.pool_managed DESC,b.created_at DESC,b.id DESC LIMIT 200`, w)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.WorkspaceSandbox{}
	for rows.Next() {
		item, scanErr := scanWorkspaceSandbox(rows.Scan)
		if scanErr != nil {
			return nil, errors.Join(scanErr, rows.Close())
		}
		out = append(out, item)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) CreateWorkspaceSandbox(ctx context.Context, w, actor string, in service.WorkspaceSandboxCreate) (service.WorkspaceSandbox, error) {
	var out service.WorkspaceSandbox
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return out, err
	}
	var templateID any
	if in.TemplateID != nil && *in.TemplateID != "" {
		var exists bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM manager_sandbox_templates WHERE workspace_id=$1 AND id=$2)`, w, *in.TemplateID).Scan(&exists); err != nil {
			return out, err
		}
		if !exists {
			return out, service.Fail("resource_not_found", 404, "沙箱模板不存在")
		}
		templateID = *in.TemplateID
	}
	id := service.NewID()
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_conversation_sandboxes(id,workspace_id,pool_managed,name,lifecycle_kind,repo_kind,template_id,keep_alive,idle_ttl_seconds,state,lifecycle,created_by)
 VALUES($1,$2,true,$3,$4,$5,$6,$7,$8,'stopped','active',$9)`,
		id, w, in.Name, in.LifecycleKind, in.RepoKind, templateID, in.KeepAlive, in.IdleTTLSeconds, actor); err != nil {
		return out, err
	}
	out, err = scanWorkspaceSandbox(tx.QueryRowContext(ctx, workspaceSandboxSelect+` WHERE b.workspace_id=$1 AND b.id=$2`, w, id).Scan)
	if err != nil {
		return out, err
	}
	out.Attachments = []service.SandboxAttachment{}
	return out, tx.Commit()
}

func (s *Store) GetWorkspaceSandbox(ctx context.Context, w, actor, id string) (service.WorkspaceSandbox, error) {
	var out service.WorkspaceSandbox
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
		return out, err
	}
	out, err = scanWorkspaceSandbox(tx.QueryRowContext(ctx, workspaceSandboxSelect+` WHERE b.workspace_id=$1 AND b.id=$2`, w, id).Scan)
	if err != nil {
		return out, visibleError(err)
	}
	out.Attachments, err = loadSandboxAttachments(ctx, tx, w, id)
	return out, err
}

func (s *Store) UpdateWorkspaceSandbox(ctx context.Context, w, actor, id string, in service.WorkspaceSandboxUpdate) (service.WorkspaceSandbox, error) {
	var out service.WorkspaceSandbox
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return out, err
	}
	var poolManaged bool
	var lifecycleKind, lifecycle string
	err = tx.QueryRowContext(ctx, `SELECT pool_managed,lifecycle_kind,lifecycle FROM manager_conversation_sandboxes WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, w, id).Scan(&poolManaged, &lifecycleKind, &lifecycle)
	if err != nil {
		return out, visibleError(err)
	}
	if !poolManaged {
		return out, service.Fail("sandbox_not_pool_managed", 409, "仅工作区沙箱池内的沙箱支持修改配置")
	}
	if lifecycle != "active" {
		return out, service.Fail("sandbox_archived", 409, "已归档或已销毁的沙箱不可修改")
	}
	if in.KeepAlive != nil && *in.KeepAlive && lifecycleKind == environment.LifecycleEphemeral {
		return out, service.Fail("invalid_argument", 400, "临时沙箱不支持常开")
	}
	_, err = tx.ExecContext(ctx, `UPDATE manager_conversation_sandboxes SET
 name=COALESCE($3,name),
 repo_kind=COALESCE($4,repo_kind),
 keep_alive=COALESCE($5,keep_alive),
 idle_ttl_seconds=CASE WHEN $7 THEN NULL ELSE COALESCE($6,idle_ttl_seconds) END
 WHERE workspace_id=$1 AND id=$2`, w, id, in.Name, in.RepoKind, in.KeepAlive, in.IdleTTLSeconds, in.ClearIdleTTL)
	if err != nil {
		return out, err
	}
	out, err = scanWorkspaceSandbox(tx.QueryRowContext(ctx, workspaceSandboxSelect+` WHERE b.workspace_id=$1 AND b.id=$2`, w, id).Scan)
	if err != nil {
		return out, err
	}
	out.Attachments, err = loadSandboxAttachments(ctx, tx, w, id)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *Store) DestroyWorkspaceSandbox(ctx context.Context, w, actor, id string) (service.WorkspaceSandbox, error) {
	var out service.WorkspaceSandbox
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return out, err
	}
	var poolManaged, hasActive, hasUnsettled bool
	var state, lifecycleKind string
	err = tx.QueryRowContext(ctx, `SELECT b.pool_managed,b.state,b.lifecycle_kind,
 EXISTS(SELECT 1 FROM manager_sandbox_attachments a WHERE a.sandbox_id=b.id AND a.state='active'),
 EXISTS(SELECT 1 FROM manager_sessions s WHERE `+sandboxMembers+` AND `+sandboxUnsettled+`)
 FROM manager_conversation_sandboxes b WHERE b.workspace_id=$1 AND b.id=$2 FOR UPDATE OF b`, w, id).Scan(&poolManaged, &state, &lifecycleKind, &hasActive, &hasUnsettled)
	if err != nil {
		return out, visibleError(err)
	}
	if !poolManaged {
		return out, service.Fail("sandbox_not_pool_managed", 409, "仅工作区沙箱池内的沙箱支持直接销毁")
	}
	if hasActive || hasUnsettled {
		return out, service.Fail("sandbox_in_use", 409, "沙箱仍有活跃挂载或未收尾会话，请先释放后再销毁")
	}
	nextLifecycle := "archived"
	if state == "stopped" && lifecycleKind == environment.LifecycleEphemeral {
		nextLifecycle = "destroyed"
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_conversation_sandboxes SET lifecycle=$3,keep_alive=false,destroyed_at=CASE WHEN $3='destroyed' THEN COALESCE(destroyed_at,now()) ELSE destroyed_at END WHERE workspace_id=$1 AND id=$2`, w, id, nextLifecycle); err != nil {
		return out, err
	}
	out, err = scanWorkspaceSandbox(tx.QueryRowContext(ctx, workspaceSandboxSelect+` WHERE b.workspace_id=$1 AND b.id=$2`, w, id).Scan)
	if err != nil {
		return out, err
	}
	out.Attachments, err = loadSandboxAttachments(ctx, tx, w, id)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func checkSandboxAttachmentConflicts(ctx context.Context, tx *sql.Tx, sandboxID string, in service.SandboxAttachmentCreate) error {
	rows, err := tx.QueryContext(ctx, `SELECT access_mode,isolation_mode,worktree_rel_path,worktree_branch,COALESCE(to_jsonb(write_scopes),'[]'::jsonb)
 FROM manager_sandbox_attachments WHERE sandbox_id=$1 AND state='active'`, sandboxID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	for rows.Next() {
		var access, isolation, wtPath, wtBranch string
		var rawScopes []byte
		if err = rows.Scan(&access, &isolation, &wtPath, &wtBranch, &rawScopes); err != nil {
			return errors.Join(err, rows.Close())
		}
		scopes, unmarshalErr := unmarshalStringSlice(rawScopes)
		if unmarshalErr != nil {
			return errors.Join(unmarshalErr, rows.Close())
		}
		if in.IsolationMode == environment.IsolationGitWorktree && isolation == environment.IsolationGitWorktree {
			if wtPath == in.WorktreeRelPath || wtBranch == in.WorktreeBranch {
				return errors.Join(service.Fail("sandbox_worktree_conflict", 409, "目标 Worktree 路径或分支已被其他活跃会话占用"), rows.Close())
			}
		}
		if in.IsolationMode == environment.IsolationDirLock && access == environment.AccessReadWrite && isolation == environment.IsolationDirLock {
			for _, existing := range scopes {
				for _, requested := range in.WriteScopes {
					if service.WriteScopesOverlap(existing, requested) {
						return errors.Join(service.Fail("sandbox_path_lock_conflict", 409, "目录写锁范围与活跃会话冲突"), rows.Close())
					}
				}
			}
		}
	}
	return errors.Join(rows.Err(), rows.Close())
}

func (s *Store) AttachSandboxSession(ctx context.Context, w, actor, sandboxID string, in service.SandboxAttachmentCreate) (service.SandboxAttachment, error) {
	var out service.SandboxAttachment
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, false); err != nil {
		return out, err
	}
	var lifecycle, repoKind string
	err = tx.QueryRowContext(ctx, `SELECT `+sandboxLifecycle+`,b.repo_kind
 FROM manager_conversation_sandboxes b
 LEFT JOIN manager_conversations c ON c.id=b.conversation_id
 LEFT JOIN manager_sessions owner ON owner.id=b.session_id
 LEFT JOIN manager_task_spaces p ON p.id=owner.task_space_id
 WHERE b.workspace_id=$1 AND b.id=$2 FOR UPDATE OF b`, w, sandboxID).Scan(&lifecycle, &repoKind)
	if err != nil {
		return out, visibleError(err)
	}
	if lifecycle != "active" {
		return out, service.Fail("sandbox_archived", 409, "沙箱已归档或已销毁，不能挂载新会话")
	}
	if in.IsolationMode == environment.IsolationGitWorktree && repoKind != environment.RepoGit {
		return out, service.Fail("sandbox_git_required", 409, "Git Worktree 隔离要求沙箱仓库类型为 git")
	}
	var sessionLifecycle, agentID, agentName string
	var sessionEngine sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT s.lifecycle,s.agent_id,COALESCE(a.name,''),s.engine_id
 FROM manager_sessions s JOIN platform_agents a ON a.id=s.agent_id
 WHERE s.workspace_id=$1 AND s.id=$2 FOR UPDATE OF s`, w, in.SessionID).Scan(&sessionLifecycle, &agentID, &agentName, &sessionEngine)
	if err != nil {
		return out, visibleError(err)
	}
	if sessionLifecycle != "active" {
		return out, service.Fail("session_archived", 409, "已归档的会话不能挂载沙箱")
	}
	if sessionEngine.Valid {
		return out, service.Fail("session_running", 409, "运行中的会话需先释放执行归属后再切换沙箱挂载")
	}
	if err = checkSandboxAttachmentConflicts(ctx, tx, sandboxID, in); err != nil {
		return out, err
	}
	scopesJSON, err := json.Marshal(in.WriteScopes)
	if err != nil {
		return out, err
	}
	id := service.NewID()
	var rawScopes []byte
	err = tx.QueryRowContext(ctx, `INSERT INTO manager_sandbox_attachments(id,workspace_id,sandbox_id,session_id,agent_id,access_mode,isolation_mode,worktree_rel_path,worktree_branch,write_scopes)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,ARRAY(SELECT jsonb_array_elements_text($10::jsonb)))
 RETURNING id,workspace_id,sandbox_id,session_id,agent_id,access_mode,isolation_mode,worktree_rel_path,worktree_branch,COALESCE(to_jsonb(write_scopes),'[]'::jsonb),state,created_at,released_at`,
		id, w, sandboxID, in.SessionID, agentID, in.AccessMode, in.IsolationMode, in.WorktreeRelPath, in.WorktreeBranch, scopesJSON).
		Scan(&out.ID, &out.WorkspaceID, &out.SandboxID, &out.SessionID, &out.AgentID, &out.AccessMode, &out.IsolationMode, &out.WorktreeRelPath, &out.WorktreeBranch, &rawScopes, &out.State, &out.CreatedAt, &out.ReleasedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return out, service.Fail("sandbox_attachment_exists", 409, "该会话已存在活跃沙箱挂载，请先释放原挂载")
		}
		return out, err
	}
	out.AgentName = agentName
	out.WriteScopes, err = unmarshalStringSlice(rawScopes)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *Store) ReleaseSandboxAttachment(ctx context.Context, w, actor, sandboxID, attachmentID string) (service.SandboxAttachment, error) {
	var out service.SandboxAttachment
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, false); err != nil {
		return out, err
	}
	var poolManaged bool
	var lifecycleKind, state string
	err = tx.QueryRowContext(ctx, `SELECT pool_managed,lifecycle_kind,state FROM manager_conversation_sandboxes WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, w, sandboxID).Scan(&poolManaged, &lifecycleKind, &state)
	if err != nil {
		return out, visibleError(err)
	}
	var rawScopes []byte
	err = tx.QueryRowContext(ctx, `UPDATE manager_sandbox_attachments SET state='released',released_at=COALESCE(released_at,now())
 WHERE workspace_id=$1 AND sandbox_id=$2 AND id=$3
 RETURNING id,workspace_id,sandbox_id,session_id,agent_id,access_mode,isolation_mode,worktree_rel_path,worktree_branch,COALESCE(to_jsonb(write_scopes),'[]'::jsonb),state,created_at,released_at`,
		w, sandboxID, attachmentID).
		Scan(&out.ID, &out.WorkspaceID, &out.SandboxID, &out.SessionID, &out.AgentID, &out.AccessMode, &out.IsolationMode, &out.WorktreeRelPath, &out.WorktreeBranch, &rawScopes, &out.State, &out.CreatedAt, &out.ReleasedAt)
	if err != nil {
		return out, visibleError(err)
	}
	out.WriteScopes, err = unmarshalStringSlice(rawScopes)
	if err != nil {
		return out, err
	}
	// Ephemeral sandboxes automatically transition to archived/destroyed once their
	// last active attachment is released so the Engine reclaims container and disk files.
	if poolManaged && lifecycleKind == environment.LifecycleEphemeral {
		var remaining int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM manager_sandbox_attachments WHERE sandbox_id=$1 AND state='active'`, sandboxID).Scan(&remaining); err != nil {
			return out, err
		}
		if remaining == 0 {
			nextLifecycle := "archived"
			if state == "stopped" {
				nextLifecycle = "destroyed"
			}
			if _, err = tx.ExecContext(ctx, `UPDATE manager_conversation_sandboxes SET lifecycle=$2,destroyed_at=CASE WHEN $2='destroyed' THEN COALESCE(destroyed_at,now()) ELSE destroyed_at END WHERE id=$1 AND lifecycle='active'`, sandboxID, nextLifecycle); err != nil {
				return out, err
			}
		}
	}
	return out, tx.Commit()
}
