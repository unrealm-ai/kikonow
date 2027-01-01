package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
)

func scanEventRoute(row scanner) (service.WorkspaceEventRoute, string, error) {
	var r service.WorkspaceEventRoute
	var rawRules []byte
	var secretHash string
	var createdBy sql.NullString
	err := row.Scan(
		&r.ID, &r.WorkspaceID, &r.Name, &r.SourceKind, &r.EventType, &rawRules,
		&r.TargetAgentID, &r.TargetAgentName, &r.PromptTemplate, &secretHash, &r.Enabled,
		&createdBy, &r.CreatedAt, &r.UpdatedAt,
	)
	if err != nil {
		return r, "", err
	}
	r.MatchRules = []service.EventMatchRule{}
	if len(rawRules) > 0 {
		if err = json.Unmarshal(rawRules, &r.MatchRules); err != nil {
			return r, "", err
		}
	}
	r.HasSecret = secretHash != ""
	if createdBy.Valid {
		v := createdBy.String
		r.CreatedBy = &v
	}
	return r, secretHash, nil
}

const eventRouteColumns = `r.id,r.workspace_id,r.name,r.source_kind,r.event_type,r.match_rules,r.target_agent_id,COALESCE(a.name,''),r.prompt_template,r.secret_hash,r.enabled,r.created_by,r.created_at,r.updated_at`

func (s *Store) ListEventRoutes(ctx context.Context, w, actor string) ([]service.WorkspaceEventRoute, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+eventRouteColumns+`
 FROM manager_workspace_event_routes r LEFT JOIN platform_agents a ON a.id=r.target_agent_id
 WHERE r.workspace_id=$1 ORDER BY r.created_at DESC, r.id DESC`, w)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.WorkspaceEventRoute{}
	for rows.Next() {
		item, _, scanErr := scanEventRoute(rows)
		if scanErr != nil {
			return nil, errors.Join(scanErr, rows.Close())
		}
		out = append(out, item)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (s *Store) CreateEventRoute(ctx context.Context, w, actor string, in service.WorkspaceEventRouteCreate) (service.WorkspaceEventRoute, error) {
	var out service.WorkspaceEventRoute
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return out, err
	}
	var agentOK bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_agents WHERE workspace_id=$1 AND id=$2 FOR SHARE)`, w, in.TargetAgentID).Scan(&agentOK); err != nil {
		return out, err
	}
	if !agentOK {
		return out, service.Fail("resource_not_found", 404, "目标 AI 员工不存在")
	}
	rules := in.MatchRules
	if rules == nil {
		rules = []service.EventMatchRule{}
	}
	rulesJSON, err := json.Marshal(rules)
	if err != nil {
		return out, err
	}
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	id := service.NewID()
	secretHash := service.HashEventSecret(in.Secret)
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_workspace_event_routes(
 id,workspace_id,name,source_kind,event_type,match_rules,target_agent_id,prompt_template,secret_hash,enabled,created_by)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`,
		id, w, in.Name, in.SourceKind, in.EventType, rulesJSON, in.TargetAgentID, in.PromptTemplate, secretHash, enabled, nullID(actor)); err != nil {
		return out, err
	}
	out, _, err = scanEventRoute(tx.QueryRowContext(ctx, `SELECT `+eventRouteColumns+`
 FROM manager_workspace_event_routes r LEFT JOIN platform_agents a ON a.id=r.target_agent_id WHERE r.id=$1`, id))
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *Store) UpdateEventRoute(ctx context.Context, w, actor, routeID string, in service.WorkspaceEventRoutePatch) (service.WorkspaceEventRoute, error) {
	var out service.WorkspaceEventRoute
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return out, err
	}
	cur, secretHash, err := scanEventRoute(tx.QueryRowContext(ctx, `SELECT `+eventRouteColumns+`
 FROM manager_workspace_event_routes r LEFT JOIN platform_agents a ON a.id=r.target_agent_id
 WHERE r.workspace_id=$1 AND r.id=$2 FOR UPDATE OF r`, w, routeID))
	if err != nil {
		return out, visibleError(err)
	}
	if in.Name != nil {
		cur.Name = *in.Name
	}
	if in.SourceKind != nil {
		cur.SourceKind = *in.SourceKind
	}
	if in.EventType != nil {
		cur.EventType = *in.EventType
	}
	if in.MatchRules != nil {
		cur.MatchRules = *in.MatchRules
	}
	if in.TargetAgentID != nil {
		var agentOK bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_agents WHERE workspace_id=$1 AND id=$2 FOR SHARE)`, w, *in.TargetAgentID).Scan(&agentOK); err != nil {
			return out, err
		}
		if !agentOK {
			return out, service.Fail("resource_not_found", 404, "目标 AI 员工不存在")
		}
		cur.TargetAgentID = *in.TargetAgentID
	}
	if in.PromptTemplate != nil {
		cur.PromptTemplate = *in.PromptTemplate
	}
	if in.ClearSecret {
		secretHash = ""
	} else if in.Secret != nil {
		secretHash = service.HashEventSecret(*in.Secret)
	}
	if in.Enabled != nil {
		cur.Enabled = *in.Enabled
	}
	rulesJSON, err := json.Marshal(cur.MatchRules)
	if err != nil {
		return out, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE manager_workspace_event_routes SET
 name=$3,source_kind=$4,event_type=$5,match_rules=$6,target_agent_id=$7,prompt_template=$8,secret_hash=$9,enabled=$10,updated_at=now()
 WHERE workspace_id=$1 AND id=$2`,
		w, routeID, cur.Name, cur.SourceKind, cur.EventType, rulesJSON, cur.TargetAgentID, cur.PromptTemplate, secretHash, cur.Enabled); err != nil {
		return out, err
	}
	out, _, err = scanEventRoute(tx.QueryRowContext(ctx, `SELECT `+eventRouteColumns+`
 FROM manager_workspace_event_routes r LEFT JOIN platform_agents a ON a.id=r.target_agent_id WHERE r.id=$1`, routeID))
	if err != nil {
		return out, err
	}
	return out, tx.Commit()
}

func (s *Store) DeleteEventRoute(ctx context.Context, w, actor, routeID string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	if err = lockWorkspaceRole(ctx, tx, w, actor, true); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `DELETE FROM manager_workspace_event_routes WHERE workspace_id=$1 AND id=$2`, w, routeID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return service.Fail("resource_not_found", 404, "事件路由不存在")
	}
	return tx.Commit()
}

func (s *Store) ListEventDeliveries(ctx context.Context, w, actor string, limit int) ([]service.WorkspaceEventDelivery, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Read-only transaction.
	if err = checkWorkspaceRole(ctx, tx, w, actor, false, false); err != nil {
		return nil, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT d.id,d.workspace_id,d.route_id,COALESCE(r.name,''),d.external_event_id,
 d.source_kind,d.event_type,d.payload,d.status,d.dispatched_session_id,d.dispatched_input_id,d.error_message,d.received_at
 FROM manager_workspace_event_deliveries d LEFT JOIN manager_workspace_event_routes r ON r.id=d.route_id
 WHERE d.workspace_id=$1 ORDER BY d.received_at DESC, d.id DESC LIMIT $2`, w, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	out := []service.WorkspaceEventDelivery{}
	for rows.Next() {
		var item service.WorkspaceEventDelivery
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.RouteID, &item.RouteName, &item.ExternalEventID,
			&item.SourceKind, &item.EventType, &item.Payload, &item.Status, &item.DispatchedSessionID,
			&item.DispatchedInputID, &item.ErrorMessage, &item.ReceivedAt); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out = append(out, item)
	}
	return out, errors.Join(rows.Err(), rows.Close())
}

func (s *Store) IngestWorkspaceEvent(ctx context.Context, w string, in service.IngestWorkspaceEventInput) (service.IngestWorkspaceEventResult, error) {
	out := service.IngestWorkspaceEventResult{Deliveries: []service.WorkspaceEventDelivery{}}
	var decoded any
	if err := json.Unmarshal(in.Payload, &decoded); err != nil {
		return out, service.Fail("invalid_argument", 400, "事件载荷不是有效的 JSON")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	var wsExists bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM platform_workspaces WHERE id=$1 FOR SHARE)`, w).Scan(&wsExists); err != nil {
		return out, err
	}
	if !wsExists {
		return out, service.Fail("resource_not_found", 404, "工作区不存在")
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+eventRouteColumns+`
 FROM manager_workspace_event_routes r LEFT JOIN platform_agents a ON a.id=r.target_agent_id
 WHERE r.workspace_id=$1 AND r.enabled ORDER BY r.created_at ASC, r.id ASC`, w)
	if err != nil {
		return out, err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close checked below.
	type routeWithSecret struct {
		route      service.WorkspaceEventRoute
		secretHash string
	}
	var routes []routeWithSecret
	for rows.Next() {
		r, sh, scanErr := scanEventRoute(rows)
		if scanErr != nil {
			return out, errors.Join(scanErr, rows.Close())
		}
		routes = append(routes, routeWithSecret{route: r, secretHash: sh})
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return out, err
	}
	for _, entry := range routes {
		if !service.MatchEventRoute(entry.route, in.SourceKind, in.EventType, decoded) {
			continue
		}
		if !service.VerifyEventSecret(entry.secretHash, in.BearerSecret, in.SignatureHeader, in.RawBody) {
			return out, service.Fail("invalid_event_signature", 401, "事件路由签名或密钥验证失败")
		}
		del, dispatchErr := s.dispatchMatchedEventTx(ctx, tx, w, entry.route, in)
		if dispatchErr != nil {
			return out, dispatchErr
		}
		out.Deliveries = append(out.Deliveries, del)
		out.MatchedCount++
	}
	if out.MatchedCount == 0 {
		delID := service.NewID()
		var del service.WorkspaceEventDelivery
		err = tx.QueryRowContext(ctx, `INSERT INTO manager_workspace_event_deliveries(
 id,workspace_id,external_event_id,source_kind,event_type,payload,status)
 VALUES($1,$2,$3,$4,$5,$6,'unmatched') RETURNING received_at`,
			delID, w, in.ExternalEventID, in.SourceKind, in.EventType, in.Payload).Scan(&del.ReceivedAt)
		if err != nil {
			return out, err
		}
		del.ID, del.WorkspaceID, del.ExternalEventID = delID, w, in.ExternalEventID
		del.SourceKind, del.EventType, del.Payload, del.Status = in.SourceKind, in.EventType, in.Payload, "unmatched"
		out.Deliveries = append(out.Deliveries, del)
	}
	return out, tx.Commit()
}

func (s *Store) dispatchMatchedEventTx(ctx context.Context, tx *sql.Tx, w string, route service.WorkspaceEventRoute, in service.IngestWorkspaceEventInput) (service.WorkspaceEventDelivery, error) {
	var del service.WorkspaceEventDelivery
	var ownerID string
	if err := tx.QueryRowContext(ctx, `SELECT user_id::text FROM platform_members WHERE workspace_id=$1 AND role='owner' AND status='active' LIMIT 1`, w).Scan(&ownerID); err != nil {
		return del, err
	}
	var agentVersion, admissionEpoch int64
	var agentHarness, agentInstruction string
	var modelProfileID, platformModelID sql.NullString
	var modelVersion sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT a.version,a.admission_epoch,a.harness,a.instruction,a.model_profile_id,a.platform_model_id,
 (SELECT mp.version FROM platform_model_profiles mp WHERE mp.id=a.model_profile_id)
 FROM platform_agents a WHERE a.workspace_id=$1 AND a.id=$2 AND a.enabled FOR SHARE`, w, route.TargetAgentID).
		Scan(&agentVersion, &admissionEpoch, &agentHarness, &agentInstruction, &modelProfileID, &platformModelID, &modelVersion)
	if err != nil {
		return del, visibleError(err)
	}
	convID, err := resolveReviewerConversationTx(ctx, tx, w, route.TargetAgentID, ownerID)
	if err != nil {
		return del, err
	}
	var sessionID string
	var seq int64
	err = tx.QueryRowContext(ctx, `UPDATE manager_sessions SET last_input_seq=last_input_seq+1
 WHERE workspace_id=$1 AND conversation_id=$2 AND mode='chat' AND lifecycle='active'
 RETURNING id,last_input_seq`, w, convID).Scan(&sessionID, &seq)
	if errors.Is(err, sql.ErrNoRows) {
		sessionID = service.NewID()
		seq = 1
		cfgBytes, marshalErr := json.Marshal(service.Configuration{
			AgentVersion:    agentVersion,
			ModelProfileID:  modelProfileID.String,
			PlatformModelID: platformModelID.String,
			ModelVersion:    modelVersion.Int64,
			Harness:         agentHarness,
			Instruction:     agentInstruction,
		})
		if marshalErr != nil {
			return del, marshalErr
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO manager_sessions(
 id,workspace_id,agent_id,conversation_id,created_by,mode,title,configuration,last_input_seq)
 VALUES($1,$2,$3,$4,$5,'chat',$6,$7,1)`,
			sessionID, w, route.TargetAgentID, convID, ownerID, "Event · "+route.Name, cfgBytes); err != nil {
			return del, err
		}
	} else if err != nil {
		return del, err
	}
	inputID := service.NewID()
	prompt := service.RenderEventPrompt(route, in.SourceKind, in.EventType, in.Payload)
	if _, err = tx.ExecContext(ctx, `INSERT INTO manager_inputs(
 id,workspace_id,session_id,seq,text,submitted_by,admission_epoch,status,delivery_mode,source_kind,report_enabled,trigger_agent_loop)
 VALUES($1,$2,$3,$4,$5,$6,$7,'queued','queue','system',false,true)`,
		inputID, w, sessionID, seq, prompt, ownerID, admissionEpoch); err != nil {
		return del, err
	}
	if _, err = tx.ExecContext(ctx, `SELECT pg_notify('kiko_runtime_input_v1', $1)`, sessionID); err != nil {
		return del, err
	}
	delID := service.NewID()
	rID := route.ID
	err = tx.QueryRowContext(ctx, `INSERT INTO manager_workspace_event_deliveries(
 id,workspace_id,route_id,external_event_id,source_kind,event_type,payload,status,dispatched_session_id,dispatched_input_id)
 VALUES($1,$2,$3,$4,$5,$6,$7,'matched',$8,$9) RETURNING received_at`,
		delID, w, rID, in.ExternalEventID, in.SourceKind, in.EventType, in.Payload, sessionID, inputID).Scan(&del.ReceivedAt)
	if err != nil {
		return del, err
	}
	del.ID, del.WorkspaceID, del.RouteID, del.RouteName = delID, w, &rID, route.Name
	del.ExternalEventID, del.SourceKind, del.EventType, del.Payload, del.Status = in.ExternalEventID, in.SourceKind, in.EventType, in.Payload, "matched"
	del.DispatchedSessionID, del.DispatchedInputID = &sessionID, &inputID
	return del, nil
}
