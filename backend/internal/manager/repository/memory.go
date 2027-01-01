package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func scanEmployeeMemory(row scanner) (service.EmployeeMemory, error) {
	var m service.EmployeeMemory
	var createdBy sql.NullString
	var validUntil sql.NullTime
	err := row.Scan(
		&m.ID, &m.WorkspaceID, &m.AgentID, &m.MemoryKind, &m.SubjectKey,
		&m.Title, &m.Content, &m.StructuredFacts, &m.SourceRef, &m.Confidence,
		&validUntil, &createdBy, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return m, err
	}
	if validUntil.Valid {
		t := validUntil.Time
		m.ValidUntil = &t
	}
	if createdBy.Valid {
		v := createdBy.String
		m.CreatedBy = &v
	}
	return m, nil
}

const memoryColumns = `id,workspace_id,agent_id,memory_kind,subject_key,title,content,structured_facts,source_ref,confidence,valid_until,created_by,created_at,updated_at`

func (s *Store) UpsertEmployeeMemory(ctx context.Context, w, actor, agentID string, in service.RememberMemoryInput) (service.EmployeeMemory, error) {
	var out service.EmployeeMemory
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if actor != "" {
		if err = lockWorkspaceRole(ctx, tx, w, actor, false); err != nil {
			return out, err
		}
	}
	var exists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_agents WHERE workspace_id=$1 AND id=$2 FOR SHARE)`, w, agentID).Scan(&exists); err != nil {
		return out, err
	}
	if !exists {
		return out, service.Fail("resource_not_found", 404, "员工不存在")
	}
	out, err = upsertEmployeeMemoryTx(ctx, tx, w, actor, agentID, in)
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func upsertEmployeeMemoryTx(ctx context.Context, tx *sql.Tx, w, actor, agentID string, in service.RememberMemoryInput) (service.EmployeeMemory, error) {
	confidence := 0.85
	if in.Confidence != nil {
		confidence = *in.Confidence
	}
	var validUntil any
	if in.TTLHours != nil {
		validUntil = time.Now().UTC().Add(time.Duration(*in.TTLHours) * time.Hour)
	}
	id := service.NewID()
	if in.SubjectKey != "" {
		out, err := scanEmployeeMemory(tx.QueryRowContext(ctx, `INSERT INTO manager_employee_memories(
 id,workspace_id,agent_id,memory_kind,subject_key,title,content,structured_facts,source_ref,confidence,valid_until,created_by)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
 ON CONFLICT (workspace_id,agent_id,memory_kind,subject_key) WHERE subject_key <> '' DO UPDATE SET
 title=EXCLUDED.title,
 content=EXCLUDED.content,
 structured_facts=EXCLUDED.structured_facts,
 source_ref=EXCLUDED.source_ref,
 confidence=EXCLUDED.confidence,
 valid_until=EXCLUDED.valid_until,
 updated_at=now()
 RETURNING `+memoryColumns,
			id, w, agentID, in.MemoryKind, in.SubjectKey, in.Title, in.Content,
			in.StructuredFacts, in.SourceRef, confidence, validUntil, nullID(actor)))
		return out, err
	}
	return scanEmployeeMemory(tx.QueryRowContext(ctx, `INSERT INTO manager_employee_memories(
 id,workspace_id,agent_id,memory_kind,subject_key,title,content,structured_facts,source_ref,confidence,valid_until,created_by)
 VALUES($1,$2,$3,$4,'',$5,$6,$7,$8,$9,$10,$11)
 RETURNING `+memoryColumns,
		id, w, agentID, in.MemoryKind, in.Title, in.Content,
		in.StructuredFacts, in.SourceRef, confidence, validUntil, nullID(actor)))
}

func (s *Store) SearchEmployeeMemories(ctx context.Context, w, actor, agentID string, q service.MemorySearchQuery) ([]service.EmployeeMemory, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if actor != "" {
		if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
			return nil, err
		}
	}
	query := strings.TrimSpace(q.Query)
	limit := q.Limit
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+memoryColumns+`
 FROM manager_employee_memories
 WHERE workspace_id=$1 AND agent_id=$2
 AND ($3='' OR memory_kind=$3)
 AND (valid_until IS NULL OR valid_until > now())
 AND ($4='' OR search_text @@ plainto_tsquery('simple', $4)
      OR strpos(lower(title || ' ' || content || ' ' || subject_key), lower($4)) > 0)
 ORDER BY
   CASE WHEN $4='' THEN 0::real ELSE ts_rank(search_text, plainto_tsquery('simple', $4)) END DESC,
   updated_at DESC, id DESC
 LIMIT $5`, w, agentID, q.MemoryKind, query, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.EmployeeMemory{}
	for rows.Next() {
		item, scanErr := scanEmployeeMemory(rows)
		if scanErr != nil {
			return nil, errors.Join(scanErr, rows.Close())
		}
		out = append(out, item)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (s *Store) DeleteEmployeeMemory(ctx context.Context, w, actor, agentID, memoryID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if actor != "" {
		if err = lockWorkspaceRole(ctx, tx, w, actor, false); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM manager_employee_memories WHERE workspace_id=$1 AND agent_id=$2 AND id=$3`, w, agentID, memoryID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return service.Fail("resource_not_found", 404, "记忆条目不存在")
	}
	return tx.Commit()
}

func (s *Store) RecallEmployeeTaskMemories(ctx context.Context, w, actor, agentID, query string, limit int) ([]service.TaskMemoryRecord, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if actor != "" {
		if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
			return nil, err
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT k.id,COALESCE(k.card_title,''),k.card_edition,COALESCE(ed.state,'working'),
 COALESCE(ed.requirements,''),COALESCE(ed.result,''),
 COALESCE(pv.plan_version,0),COALESCE(pv.summary,''),
 COALESCE(rv.review_verdict,''),COALESCE(rv.output_summary,''),
 COALESCE(pv.created_at,k.created_at)
 FROM manager_tasks k
 LEFT JOIN manager_task_card_editions ed ON ed.task_id=k.id AND ed.edition=k.card_edition
 LEFT JOIN LATERAL (
   SELECT plan_version,summary,created_at FROM manager_task_plan_versions
   WHERE task_id=k.id AND edition=k.card_edition ORDER BY plan_version DESC LIMIT 1
 ) pv ON true
 LEFT JOIN LATERAL (
   SELECT review_verdict,output_summary FROM manager_task_step_runs
   WHERE task_id=k.id AND edition=k.card_edition AND session_role='reviewer' AND review_verdict<>''
   ORDER BY finished_at DESC NULLS LAST,id DESC LIMIT 1
 ) rv ON true
 WHERE k.workspace_id=$1 AND k.agent_id=$2 AND k.card_title IS NOT NULL
 AND ($3='' OR strpos(lower(coalesce(k.card_title,'') || ' ' || coalesce(ed.requirements,'') || ' ' || coalesce(ed.result,'') || ' ' || coalesce(pv.summary,'')), lower($3)) > 0)
 ORDER BY COALESCE(pv.created_at,k.created_at) DESC, k.id DESC
 LIMIT $4`, w, agentID, query, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.TaskMemoryRecord{}
	for rows.Next() {
		var r service.TaskMemoryRecord
		if err = rows.Scan(&r.TaskID, &r.Title, &r.Edition, &r.State, &r.Requirements, &r.Result,
			&r.LatestPlanVersion, &r.PlanSummary, &r.ReviewVerdict, &r.ReviewSummary, &r.UpdatedAt); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out = append(out, r)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (s *Store) LookupWorkspaceOrg(ctx context.Context, w, actor, query, kind string, limit int) (service.OrgLookupResult, error) {
	out := service.OrgLookupResult{
		People:      []service.OrgPersonItem{},
		Departments: []service.OrgDepartmentItem{},
		Employees:   []service.OrgEmployeeItem{},
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if actor != "" {
		if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
			return out, err
		}
	}
	if kind == "all" || kind == "people" {
		if out.People, err = loadOrgPeopleTx(ctx, tx, w, query, limit); err != nil {
			return out, err
		}
	}
	if kind == "all" || kind == "departments" {
		if out.Departments, err = loadOrgDepartmentsTx(ctx, tx, w, query, limit); err != nil {
			return out, err
		}
	}
	if kind == "all" || kind == "employees" {
		if out.Employees, err = loadOrgEmployeesTx(ctx, tx, w, query, limit); err != nil {
			return out, err
		}
	}
	return out, nil
}

func loadOrgPeopleTx(ctx context.Context, tx *sql.Tx, w, query string, limit int) ([]service.OrgPersonItem, error) {
	rows, err := tx.QueryContext(ctx, `SELECT u.binding_id,b.provider,u.user_id,u.display_name,
 u.department_ids,u.direct_manager_id,COALESCE(mgr.display_name,''),u.aliases
 FROM platform_channel_directory_users u
 JOIN platform_channel_directory_state d ON d.binding_id=u.binding_id
 JOIN platform_channel_bindings b ON b.id=d.binding_id
 LEFT JOIN platform_channel_directory_users mgr ON mgr.binding_id=u.binding_id AND mgr.user_id=u.direct_manager_id
 WHERE b.workspace_id=$1 AND b.enabled AND u.status='active'
 AND ($2='' OR strpos(lower(u.display_name || ' ' || u.user_id || ' ' || u.aliases::text), lower($2)) > 0)
 ORDER BY lower(u.display_name), u.user_id LIMIT $3`, w, query, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.OrgPersonItem{}
	for rows.Next() {
		var p service.OrgPersonItem
		var rawDepts, rawAliases []byte
		var mgrID sql.NullString
		if err = rows.Scan(&p.BindingID, &p.Provider, &p.UserID, &p.DisplayName, &rawDepts, &mgrID, &p.DirectManagerName, &rawAliases); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if p.DepartmentIDs, err = unmarshalStringSlice(rawDepts); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if p.Aliases, err = unmarshalStringSlice(rawAliases); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if mgrID.Valid && mgrID.String != "" {
			v := mgrID.String
			p.DirectManagerID = &v
		}
		out = append(out, p)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func loadOrgDepartmentsTx(ctx context.Context, tx *sql.Tx, w, query string, limit int) ([]service.OrgDepartmentItem, error) {
	rows, err := tx.QueryContext(ctx, `SELECT dep.binding_id,b.provider,dep.department_id,dep.display_name,dep.parent_id,
 dep.leader_ids,
 COALESCE((SELECT jsonb_agg(u.display_name ORDER BY u.display_name)
   FROM platform_channel_directory_users u
   WHERE u.binding_id=dep.binding_id AND u.user_id IN (SELECT jsonb_array_elements_text(dep.leader_ids))),'[]'::jsonb)
 FROM platform_channel_directory_departments dep
 JOIN platform_channel_directory_state d ON d.binding_id=dep.binding_id
 JOIN platform_channel_bindings b ON b.id=d.binding_id
 WHERE b.workspace_id=$1 AND b.enabled
 AND ($2='' OR strpos(lower(dep.display_name || ' ' || dep.department_id), lower($2)) > 0)
 ORDER BY lower(dep.display_name), dep.department_id LIMIT $3`, w, query, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.OrgDepartmentItem{}
	for rows.Next() {
		var dep service.OrgDepartmentItem
		var rawLeaders, rawNames []byte
		if err = rows.Scan(&dep.BindingID, &dep.Provider, &dep.DepartmentID, &dep.DisplayName, &dep.ParentID, &rawLeaders, &rawNames); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if dep.LeaderIDs, err = unmarshalStringSlice(rawLeaders); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		if dep.LeaderNames, err = unmarshalStringSlice(rawNames); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out = append(out, dep)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func loadOrgEmployeesTx(ctx context.Context, tx *sql.Tx, w, query string, limit int) ([]service.OrgEmployeeItem, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id,name,role,enabled
 FROM platform_agents
 WHERE workspace_id=$1
 AND ($2='' OR strpos(lower(name || ' ' || role), lower($2)) > 0)
 ORDER BY enabled DESC, lower(name), id LIMIT $3`, w, query, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.OrgEmployeeItem{}
	for rows.Next() {
		var emp service.OrgEmployeeItem
		if err = rows.Scan(&emp.AgentID, &emp.Name, &emp.Role, &emp.Enabled); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out = append(out, emp)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}
