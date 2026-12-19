-- +goose Up
ALTER TABLE manager_channel_inbox ADD COLUMN process_attempts integer NOT NULL DEFAULT 0;
ALTER TABLE manager_task_card_handoffs ADD COLUMN retry_at timestamp with time zone;
ALTER TABLE manager_triggers ADD COLUMN schedule_retry_at timestamp with time zone;
ALTER TABLE manager_triggers ADD COLUMN schedule_failure_count integer NOT NULL DEFAULT 0;

-- Routine Pi restarts update native_session_id without altering the task scope
-- or configuration that the confirmation is guarding.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_human_continuation_context(r manager_human_requests, s manager_sessions, decision jsonb) RETURNS jsonb
    LANGUAGE sql STABLE
    AS $$
 SELECT jsonb_build_object(
     'requestId', r.id, 'version', r.version::text,
     'questionDigest', encode(sha256(convert_to(r.question::text, 'UTF8')), 'hex'),
     'question', r.question, 'answer', decision,
     'source', jsonb_build_object('sessionId', s.id, 'turnId', r.turn_id,
         'inputId', r.input_id, 'authorityInputId', r.authority_input_id,
         'stopRevision', s.stop_revision, 'configuration', s.configuration));
$$;
-- +goose StatementEnd

-- Normalize pre-upgrade continuation snapshots so existing pending/approved
-- confirmation requests remain answerable and replaceable after upgrade.
UPDATE manager_human_requests
SET continuation_context = jsonb_set(continuation_context, '{source}', (continuation_context->'source') - 'nativeSessionId')
WHERE continuation_context IS NOT NULL AND continuation_context->'source' ? 'nativeSessionId';

-- Existing confirmations and already-approved resumes (require_employee_use=false)
-- must not be invalidated solely by transient directory snapshot TTL expiry or
-- channel credential rotation (connection_generation bump). Tenant, binding,
-- identity_epoch, enabled status and user status boundaries remain enforced.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_human_recipient_name(workspace uuid, agent uuid, recipient jsonb, require_employee_use boolean) RETURNS text
    LANGUAGE sql STABLE
    AS $$
 SELECT CASE
 WHEN NOT COALESCE(recipient @> jsonb_build_object('kind','user','workspace_id',workspace::text,'agent_id',agent::text),false) THEN NULL
 WHEN recipient->>'provider'='web' THEN (
  SELECT ac.name FROM platform_accounts ac
  WHERE ac.mcp_workspace_id IS NULL AND ac.id=CASE WHEN pg_input_is_valid(recipient->>'external_id','uuid') THEN (recipient->>'external_id')::uuid END
  AND EXISTS(SELECT 1 FROM platform_agents a JOIN platform_members m
    ON m.workspace_id=a.workspace_id AND m.user_id=ac.id
    WHERE a.workspace_id=workspace AND a.id=agent AND a.enabled AND m.status='active')
  AND (NOT require_employee_use OR platform_agent_web_allowed(workspace,agent,ac.id)))
 ELSE (
  SELECT candidate.name
  FROM platform_channel_bindings b
  JOIN platform_agents a ON a.id=b.agent_id AND a.workspace_id=b.workspace_id
  CROSS JOIN LATERAL (
   SELECT u.display_name AS name FROM platform_channel_directory_state d
   JOIN platform_channel_directory_users u ON u.binding_id=d.binding_id
   WHERE b.provider IN ('feishu','dingtalk') AND d.binding_id=b.id AND d.identity_epoch=b.identity_epoch
   AND (NOT require_employee_use OR d.connection_generation=b.connection_generation)
   AND d.external_tenant_id=b.external_tenant_id
   AND d.full_snapshot AND (NOT require_employee_use OR d.expires_at>now())
   AND u.user_id=recipient->>'external_id' AND u.status IN ('active','unknown')
   UNION ALL
   SELECT COALESCE(c.display_name,m.search_user_id)
   FROM platform_wecom_identity_mappings m LEFT JOIN platform_wecom_contacts c
    ON c.binding_id=m.binding_id AND c.identity_epoch=m.identity_epoch
    AND c.connection_generation=m.connection_generation AND c.search_user_id=m.search_user_id
   WHERE b.provider='wecom' AND m.binding_id=b.id AND m.identity_epoch=b.identity_epoch
   AND (NOT require_employee_use OR m.connection_generation=b.connection_generation)
   AND m.callback_user_id=recipient->>'external_id'
   LIMIT 1
  ) candidate
  WHERE b.workspace_id=workspace AND b.agent_id=agent AND a.enabled AND b.enabled
  AND b.id::text=recipient->>'binding_id' AND b.provider=recipient->>'provider'
  AND b.external_tenant_id<>'' AND b.external_tenant_id=recipient->>'tenant_id' AND b.bot_open_id<>''
  AND (b.provider='feishu' OR b.identity_verified_generation=b.connection_generation)
  AND b.identity_epoch::text=recipient->>'identity_epoch'
  AND (NOT require_employee_use OR b.connection_generation::text=recipient->>'connection_generation')
  AND recipient->>'identity_namespace'=CASE WHEN b.provider='feishu' THEN 'open_id' ELSE 'user_id' END
  AND (NOT require_employee_use OR platform_channel_actor_access_allowed(b.id,b.access,recipient->>'external_id',false)))
 END;
$$;
-- +goose StatementEnd

-- Flatten the 17-level recursive manager_input_actor_before_* and
-- manager_input_admission_before_* wrapper stacks into direct SQL evaluators
-- while preserving exact authorization semantics for all input types.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_actor_before_human_resume(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT CASE
 WHEN i.notification_id IS NOT NULL AND c.channel_binding_id IS NOT NULL THEN
  NOT i.trigger_agent_loop AND n.status='sent' AND n.context_status='admitted' AND s.conversation_id=n.conversation_id
  AND c.lifecycle='active' AND a.enabled AND a.admission_epoch=i.admission_epoch AND s.lifecycle='active' AND s.mode='chat'
  AND i.workspace_id=c.workspace_id AND a.id=c.agent_id AND c.channel_chat_type='group'
  AND b.enabled AND b.provider='feishu' AND b.agent_id=a.id AND b.identity_epoch=c.channel_identity_epoch
  AND b.external_tenant_id=c.channel_tenant_id AND b.external_tenant_id=n.target->>'tenant_id'
  AND b.connection_generation=(n.target->>'generation')::bigint
  AND manager_channel_group_allowed(b.id,b.identity_epoch,c.channel_tenant_id,c.external_chat_id,c.channel_thread_id)
 WHEN i.notification_id IS NOT NULL THEN
  NOT i.trigger_agent_loop AND n.status='sent' AND n.context_status='admitted' AND s.conversation_id=n.conversation_id
  AND c.lifecycle='active' AND a.enabled AND a.admission_epoch=i.admission_epoch AND s.lifecycle='active' AND s.mode='chat'
  AND i.workspace_id=c.workspace_id AND a.id=c.agent_id
  AND c.web_group_id IS NOT NULL AND EXISTS(
   SELECT 1 FROM platform_web_groups g JOIN platform_web_group_agents ga ON ga.group_id=g.id
   WHERE g.id=c.web_group_id AND g.status='active' AND ga.agent_id=c.agent_id AND ga.status='active'
   AND g.admission_epoch=c.web_group_epoch AND ga.admission_epoch=c.web_group_agent_epoch)
 WHEN i.trigger_event_id IS NOT NULL THEN manager_trigger_input_allowed(i.id)
 WHEN s.task_space_id IS NOT NULL THEN
  i.channel_principal_id IS NULL AND manager_task_space_actor_allowed(s.task_space_id,i.submitted_by::text,s.agent_id)
  AND s.task_space_agent_epoch=tsg.admission_epoch
 ELSE COALESCE(manager_ordinary_task_from_admitted_chat(i.id), CASE
  WHEN c.web_group_id IS NOT NULL THEN
   manager_web_group_actor_allowed(c.id,i.submitted_by)
   AND EXISTS(SELECT 1 FROM platform_web_group_members gm WHERE gm.group_id=c.web_group_id AND gm.user_id=i.submitted_by AND gm.admission_epoch=i.web_group_member_epoch)
  ELSE
   manager_input_actor_policy_allowed(i.id) AND NOT EXISTS(
    SELECT 1 FROM manager_channel_principals p
    LEFT JOIN manager_channel_inbox ib ON ib.input_id=i.id
    WHERE p.id=i.channel_principal_id AND c.channel_chat_type='group' AND (
     EXISTS(SELECT 1 FROM manager_channel_groups cg WHERE cg.binding_id=c.channel_binding_id AND cg.identity_epoch=c.channel_identity_epoch AND cg.external_tenant_id=c.channel_tenant_id AND cg.external_chat_id=c.external_chat_id AND cg.watermark_ms>COALESCE(ib.trigger_created_at_ms,(extract(epoch FROM i.created_at)*1000)::bigint))
     OR EXISTS(SELECT 1 FROM manager_channel_group_members cm WHERE cm.binding_id=c.channel_binding_id AND cm.identity_epoch=c.channel_identity_epoch AND cm.external_tenant_id=c.channel_tenant_id AND cm.external_chat_id=c.external_chat_id AND cm.member_id=p.external_user_id AND cm.watermark_ms>COALESCE(ib.trigger_created_at_ms,(extract(epoch FROM i.created_at)*1000)::bigint))))
  END)
 END
 FROM manager_inputs i
 JOIN manager_sessions s ON s.id=i.session_id
 LEFT JOIN manager_conversations c ON c.id=s.conversation_id
 LEFT JOIN manager_trigger_notifications n ON n.id=i.notification_id
 LEFT JOIN platform_agents a ON a.id=s.agent_id
 LEFT JOIN platform_channel_bindings b ON b.id=c.channel_binding_id
 LEFT JOIN manager_task_space_agents tsg ON tsg.task_space_id=s.task_space_id AND tsg.agent_id=s.agent_id
 WHERE i.id=input_id;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_actor_before_card_handoff(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $_$
 SELECT CASE
 WHEN g.card_task_id IS NOT NULL AND g.session_id<>i.session_id THEN EXISTS (
  SELECT FROM manager_tasks k JOIN manager_sessions dst ON dst.task_id=k.id
  JOIN manager_sessions src ON src.id=k.source_chat_session_id JOIN manager_inputs original ON original.id=g.input_id
  JOIN manager_inputs first_input ON first_input.id=dst.initial_input_id JOIN manager_conversations c ON c.id=k.conversation_id
  JOIN manager_task_card_inputs b ON b.input_id=i.id AND b.task_id=k.id
  JOIN manager_task_card_editions ed ON (ed.task_id,ed.edition)=(b.task_id,b.edition)
  WHERE k.id=g.card_task_id AND k.card_edition=g.card_edition AND b.edition=g.card_edition AND ed.state<>'stopped'
    AND src.id=g.session_id AND dst.id=i.session_id AND i.workspace_id=g.workspace_id AND dst.workspace_id=g.workspace_id
    AND src.mode='chat' AND src.conversation_id=dst.conversation_id AND src.agent_id=dst.agent_id
    AND src.lifecycle='active' AND dst.lifecycle='active' AND c.lifecycle='active'
    AND src.stop_revision=g.stop_revision AND src.applied_stop_revision=g.stop_revision
    AND dst.stop_revision=0 AND dst.applied_stop_revision=0 AND g.status IN ('ready','failed')
    AND original.session_id=src.id AND first_input.session_id=dst.id AND manager_web_chat_allowed(c,i.submitted_by)
    AND original.submitted_by=i.submitted_by AND first_input.submitted_by=i.submitted_by
    AND first_input.admission_epoch=i.admission_epoch AND (original.chat_admission_snapshot IS NOT NULL OR original.admission_epoch=i.admission_epoch)
    AND manager_runtime_input_actor_allowed(original.id) AND manager_runtime_input_actor_allowed(first_input.id)
 )
 WHEN i.video_generation_id IS NOT NULL THEN EXISTS (
  SELECT FROM platform_video_generations vg JOIN manager_inputs src ON src.id=vg.input_id
  JOIN manager_sessions s ON s.id=vg.session_id JOIN platform_agents a ON a.id=s.agent_id
  WHERE vg.id=i.video_generation_id AND vg.status IN ('ready','failed') AND vg.session_id=i.session_id AND vg.workspace_id=i.workspace_id
  AND src.session_id=i.session_id AND src.seq<i.seq AND src.admission_epoch=i.admission_epoch AND manager_execution_epoch_matches(src.id,a.admission_epoch)
  AND s.lifecycle='active' AND s.stop_revision=vg.stop_revision AND s.applied_stop_revision=vg.stop_revision
  AND src.submitted_by IS NOT DISTINCT FROM i.submitted_by AND src.channel_principal_id IS NOT DISTINCT FROM i.channel_principal_id
  AND src.channel_generation IS NOT DISTINCT FROM i.channel_generation AND src.trigger_event_id IS NOT DISTINCT FROM i.trigger_event_id
  AND src.web_group_member_epoch IS NOT DISTINCT FROM i.web_group_member_epoch
  AND NOT EXISTS(SELECT FROM manager_human_requests h WHERE h.id=src.human_request_id AND h.state='revised')
  AND manager_runtime_input_actor_allowed(src.id)
 )
 WHEN i.work_assignment_id IS NOT NULL THEN manager_work_input_allowed(i.id)
 WHEN i.work_submission_id IS NOT NULL THEN manager_work_result_allowed(i.id)
 WHEN i.human_request_id IS NOT NULL AND EXISTS(
  SELECT 1 FROM manager_human_requests h JOIN manager_inputs root ON root.id=h.authority_input_id
  WHERE h.id=i.human_request_id AND root.work_submission_id IS NOT NULL
 ) THEN EXISTS(
  SELECT 1 FROM manager_human_requests h JOIN manager_inputs root ON root.id=h.authority_input_id
  WHERE h.id=i.human_request_id AND h.resume_input_id=i.id
  AND (h.state='approved' OR (h.state='revised' AND h.answer->>'decision'='revise')) AND h.session_id=i.session_id
  AND i.admission_epoch=root.admission_epoch AND i.submitted_by IS NOT DISTINCT FROM root.submitted_by
  AND i.channel_principal_id IS NOT DISTINCT FROM root.channel_principal_id AND i.channel_generation IS NOT DISTINCT FROM root.channel_generation
  AND i.trigger_event_id IS NOT DISTINCT FROM root.trigger_event_id
  AND manager_human_recipient_name(i.workspace_id,h.agent_id,h.recipient,false) IS NOT NULL
  AND manager_work_result_allowed(root.id)
 )
 WHEN i.human_request_id IS NOT NULL THEN manager_human_resume_allowed(i.id)
 ELSE manager_input_actor_before_human_resume(i.id)
 END
 FROM manager_inputs i LEFT JOIN platform_video_generations g ON g.id=i.video_generation_id WHERE i.id=$1;
$_$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_actor_before_web_card_comment(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $_$
 SELECT COALESCE(manager_admitted_card_handoff_input_live(i.id), CASE
 WHEN s.card_released_at IS NOT NULL THEN false
 WHEN i.card_handoff_id IS NULL THEN manager_input_actor_before_card_handoff(i.id)
 ELSE EXISTS (
  SELECT FROM manager_task_card_handoffs h JOIN manager_tasks k ON k.id=h.task_id
  JOIN platform_agents target ON target.id=h.target_agent_id
  JOIN platform_agents sender ON sender.id=h.source_agent_id
  JOIN manager_inputs authority ON authority.id=h.authority_input_id
  JOIN manager_sessions origin ON origin.id=authority.session_id
  WHERE h.id=i.card_handoff_id AND h.state='committed' AND h.destination_session_id=s.id AND k.id=s.task_id
  AND k.workspace_id=i.workspace_id AND target.workspace_id=k.workspace_id AND sender.workspace_id=k.workspace_id
  AND s.agent_id=target.id AND target.enabled AND sender.enabled AND target.admission_epoch=i.admission_epoch
  AND target.admission_epoch=h.target_epoch AND manager_work_receiver_allows(target.id,sender.id)
  AND s.lifecycle='active' AND origin.lifecycle='active' AND manager_input_actor_before_card_handoff(authority.id)
  AND (i.id=s.initial_input_id OR (i.card_control_supplement AND i.source_kind='system' AND i.focus_task_id=k.id) OR EXISTS(
   SELECT FROM manager_human_requests q WHERE q.id=i.human_request_id
   AND q.resume_input_id=i.id AND q.session_id=s.id AND q.card_task_id=k.id
   AND q.state IN ('approved','revised') AND manager_task_card_confirmation_current(q,s)
   AND manager_human_recipient_name(q.workspace_id,q.agent_id,q.recipient,false) IS NOT NULL))
 ) END)
 FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id WHERE i.id=$1;
$_$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_actor_allowed(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $_$
 SELECT CASE
 WHEN i.process_completion_id IS NOT NULL THEN EXISTS(
  SELECT FROM manager_process_completions p JOIN manager_turns t ON t.id=p.origin_turn_id
  JOIN manager_inputs src ON src.id=t.input_id
  JOIN manager_sessions s ON s.id=p.session_id JOIN platform_agents a ON a.id=s.agent_id
  WHERE p.process_id=i.process_completion_id AND p.session_id=i.session_id AND p.workspace_id=i.workspace_id
  AND src.seq<i.seq AND src.seq>s.stop_input_seq AND src.admission_epoch=i.admission_epoch
  AND s.lifecycle='active' AND s.card_released_at IS NULL AND s.stop_revision=s.applied_stop_revision
  AND manager_execution_epoch_matches(src.id,a.admission_epoch)
  AND src.submitted_by IS NOT DISTINCT FROM i.submitted_by AND src.channel_principal_id IS NOT DISTINCT FROM i.channel_principal_id
  AND src.channel_generation IS NOT DISTINCT FROM i.channel_generation AND src.trigger_event_id IS NOT DISTINCT FROM i.trigger_event_id
  AND src.web_group_member_epoch IS NOT DISTINCT FROM i.web_group_member_epoch
  AND src.delegated_from_input_id IS NOT DISTINCT FROM i.delegated_from_input_id
  AND src.card_handoff_id IS NOT DISTINCT FROM i.card_handoff_id
  AND NOT EXISTS(SELECT FROM manager_human_requests h WHERE h.id=src.human_request_id AND h.state='revised')
  AND manager_runtime_input_actor_allowed(src.id)
  AND (i.focus_task_id IS NULL OR EXISTS(
   SELECT FROM manager_task_card_inputs b JOIN manager_tasks k ON k.id=b.task_id
   JOIN manager_task_card_editions e ON (e.task_id,e.edition)=(k.id,k.card_edition)
   WHERE b.input_id=i.id AND b.task_id=i.focus_task_id AND b.edition=k.card_edition
   AND (i.status<>'queued' OR e.state IN ('working','awaiting_files','review'))
   AND ((s.mode='task' AND s.task_id=k.id) OR (s.mode='chat' AND k.source_chat_session_id=s.id AND NOT EXISTS(
    SELECT FROM manager_sessions ex WHERE ex.task_id=k.id AND ex.card_released_at IS NULL)))))
 )
 WHEN EXISTS(SELECT FROM manager_task_card_comments cc WHERE cc.queued_input_id=i.id) THEN EXISTS(
  SELECT FROM manager_task_card_comments cc
  JOIN manager_sessions s ON s.id=i.session_id JOIN manager_tasks k ON k.id=cc.task_id
  JOIN manager_task_card_inputs f ON f.input_id=i.id AND f.task_id=k.id AND f.edition=k.card_edition
  JOIN manager_task_card_editions ed ON ed.task_id=k.id AND ed.edition=f.edition
  JOIN platform_agents a ON a.id=s.agent_id AND a.enabled AND i.admission_epoch=a.admission_epoch
  JOIN manager_inputs authority ON authority.id=CASE WHEN s.mode='chat' THEN k.source_chat_input_id ELSE s.initial_input_id END
  WHERE cc.queued_input_id=i.id AND i.workspace_id=k.workspace_id AND s.workspace_id=k.workspace_id AND s.lifecycle='active'
   AND i.card_control_supplement AND i.focus_task_id=k.id
   AND (i.status<>'queued' OR ed.state IN ('working','awaiting_files','review'))
   AND manager_web_task_card_can_comment(k.id,cc.actor_id)
   AND ((s.mode='chat' AND k.source_chat_session_id=s.id AND authority.session_id=s.id AND NOT EXISTS(
      SELECT FROM manager_sessions dst WHERE dst.task_id=k.id AND dst.card_released_at IS NULL))
    OR (s.mode='task' AND s.task_id=k.id AND s.card_released_at IS NULL AND authority.session_id=s.id))
   AND (i.status<>'queued' OR NOT EXISTS(SELECT FROM manager_task_card_handoffs h WHERE h.task_id=k.id AND h.state IN ('preparing','safe')))
   AND (i.status<>'queued' OR NOT EXISTS(SELECT FROM manager_human_requests r WHERE r.card_task_id=k.id AND r.card_gate_released_at IS NULL
      AND (r.state IN ('preparing','pending','blocked','revised') OR (r.state='approved' AND EXISTS(
        SELECT FROM manager_inputs p WHERE p.id=r.resume_input_id AND p.status IN ('queued','started'))))))
   AND manager_input_actor_before_web_card_comment(authority.id)
 )
 ELSE manager_input_actor_before_web_card_comment(i.id)
 END
 FROM manager_inputs i WHERE i.id=$1;
$_$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_admission_allowed(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $_$
 SELECT CASE
 WHEN i.process_completion_id IS NOT NULL THEN manager_input_actor_allowed(i.id)
 WHEN s.card_released_at IS NOT NULL THEN false
 WHEN i.card_handoff_id IS NOT NULL
   OR i.video_generation_id IS NOT NULL
   OR i.work_assignment_id IS NOT NULL
   OR i.work_submission_id IS NOT NULL
   OR i.human_request_id IS NOT NULL
   OR i.notification_id IS NOT NULL
   OR i.trigger_event_id IS NOT NULL
   OR s.task_space_id IS NOT NULL
   OR c.web_group_id IS NOT NULL
   OR i.trigger_agent_loop
   OR EXISTS(SELECT FROM manager_task_card_comments cm WHERE cm.queued_input_id=i.id)
  THEN manager_input_actor_allowed(i.id)
 ELSE
  i.channel_principal_id IS NULL OR EXISTS (
   SELECT 1 FROM manager_channel_principals p
   JOIN platform_channel_bindings b ON b.id=c.channel_binding_id
   WHERE p.id=i.channel_principal_id AND p.binding_id=b.id AND b.enabled
   AND b.connection_generation=i.channel_generation AND p.external_tenant_id=c.channel_tenant_id
   AND b.external_tenant_id=p.external_tenant_id
   AND b.identity_epoch=p.identity_epoch AND b.identity_epoch=c.channel_identity_epoch
   AND b.workspace_id=i.workspace_id AND p.workspace_id=i.workspace_id
   AND b.agent_id=s.agent_id
   AND (i.channel_history_count=0 OR (COALESCE((b.history->>'enabled')::boolean,false) AND COALESCE((b.history->>'limit')::integer,0)>=i.channel_history_count))
  )
 END
 FROM manager_inputs i
 JOIN manager_sessions s ON s.id=i.session_id
 LEFT JOIN manager_conversations c ON c.id=s.conversation_id
 WHERE i.id=$1;
$_$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_human_continuation_context(r manager_human_requests, s manager_sessions, decision jsonb) RETURNS jsonb
    LANGUAGE sql STABLE
    AS $$
 SELECT jsonb_build_object(
     'requestId', r.id, 'version', r.version::text,
     'questionDigest', encode(sha256(convert_to(r.question::text, 'UTF8')), 'hex'),
     'question', r.question, 'answer', decision,
     'source', jsonb_build_object('sessionId', s.id, 'turnId', r.turn_id,
         'inputId', r.input_id, 'authorityInputId', r.authority_input_id,
         'stopRevision', s.stop_revision, 'nativeSessionId', s.native_session_id,
         'configuration', s.configuration));
$$;
-- +goose StatementEnd

-- Restore nativeSessionId into existing continuation_context snapshots so the
-- pre-000170 code continues matching unchanged execution scopes after rollback.
UPDATE manager_human_requests r
SET continuation_context = jsonb_set(
    r.continuation_context,
    '{source}',
    (r.continuation_context->'source') || jsonb_build_object('nativeSessionId', s.native_session_id)
)
FROM manager_sessions s
WHERE s.id = r.session_id
  AND r.continuation_context IS NOT NULL
  AND r.continuation_context ? 'source'
  AND NOT (r.continuation_context->'source' ? 'nativeSessionId');

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_human_recipient_name(workspace uuid, agent uuid, recipient jsonb, require_employee_use boolean) RETURNS text
    LANGUAGE sql STABLE
    AS $$
 SELECT CASE
 WHEN NOT COALESCE(recipient @> jsonb_build_object('kind','user','workspace_id',workspace::text,'agent_id',agent::text),false) THEN NULL
 WHEN recipient->>'provider'='web' THEN (
  SELECT ac.name FROM platform_accounts ac
  WHERE ac.mcp_workspace_id IS NULL AND ac.id=CASE WHEN pg_input_is_valid(recipient->>'external_id','uuid') THEN (recipient->>'external_id')::uuid END
  AND EXISTS(SELECT 1 FROM platform_agents a JOIN platform_members m
    ON m.workspace_id=a.workspace_id AND m.user_id=ac.id
    WHERE a.workspace_id=workspace AND a.id=agent AND a.enabled AND m.status='active')
  AND (NOT require_employee_use OR platform_agent_web_allowed(workspace,agent,ac.id)))
 ELSE (
  SELECT candidate.name
  FROM platform_channel_bindings b
  JOIN platform_agents a ON a.id=b.agent_id AND a.workspace_id=b.workspace_id
  CROSS JOIN LATERAL (
   SELECT u.display_name AS name FROM platform_channel_directory_state d
   JOIN platform_channel_directory_users u ON u.binding_id=d.binding_id
   WHERE b.provider IN ('feishu','dingtalk') AND d.binding_id=b.id AND d.identity_epoch=b.identity_epoch
   AND d.connection_generation=b.connection_generation AND d.external_tenant_id=b.external_tenant_id
   AND d.full_snapshot AND d.expires_at>now() AND u.user_id=recipient->>'external_id' AND u.status IN ('active','unknown')
   UNION ALL
   SELECT COALESCE(c.display_name,m.search_user_id)
   FROM platform_wecom_identity_mappings m LEFT JOIN platform_wecom_contacts c
    ON c.binding_id=m.binding_id AND c.identity_epoch=m.identity_epoch
    AND c.connection_generation=m.connection_generation AND c.search_user_id=m.search_user_id
   WHERE b.provider='wecom' AND m.binding_id=b.id AND m.identity_epoch=b.identity_epoch
   AND m.connection_generation=b.connection_generation AND m.callback_user_id=recipient->>'external_id'
  ) candidate
  WHERE b.workspace_id=workspace AND b.agent_id=agent AND a.enabled AND b.enabled
  AND b.id::text=recipient->>'binding_id' AND b.provider=recipient->>'provider'
  AND b.external_tenant_id<>'' AND b.external_tenant_id=recipient->>'tenant_id' AND b.bot_open_id<>''
  AND (b.provider='feishu' OR b.identity_verified_generation=b.connection_generation)
  AND b.identity_epoch::text=recipient->>'identity_epoch' AND b.connection_generation::text=recipient->>'connection_generation'
  AND recipient->>'identity_namespace'=CASE WHEN b.provider='feishu' THEN 'open_id' ELSE 'user_id' END
  AND (NOT require_employee_use OR platform_channel_actor_access_allowed(b.id,b.access,recipient->>'external_id',false)))
 END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_actor_before_human_resume(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT CASE WHEN i.notification_id IS NULL OR c.channel_binding_id IS NULL THEN manager_input_actor_before_im_notifications(i.id) ELSE
 NOT i.trigger_agent_loop AND n.status='sent' AND n.context_status='admitted' AND s.conversation_id=n.conversation_id
 AND c.lifecycle='active' AND a.enabled AND a.admission_epoch=i.admission_epoch AND s.lifecycle='active' AND s.mode='chat'
 AND i.workspace_id=c.workspace_id AND a.id=c.agent_id AND c.channel_chat_type='group'
 AND b.enabled AND b.provider='feishu' AND b.agent_id=a.id AND b.identity_epoch=c.channel_identity_epoch
 AND b.external_tenant_id=c.channel_tenant_id AND b.external_tenant_id=n.target->>'tenant_id'
 AND b.connection_generation=(n.target->>'generation')::bigint
 AND manager_channel_group_allowed(b.id,b.identity_epoch,c.channel_tenant_id,c.external_chat_id,c.channel_thread_id)
 END FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id LEFT JOIN manager_trigger_notifications n ON n.id=i.notification_id LEFT JOIN manager_conversations c ON c.id=s.conversation_id LEFT JOIN platform_agents a ON a.id=s.agent_id LEFT JOIN platform_channel_bindings b ON b.id=c.channel_binding_id WHERE i.id=input_id;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_actor_before_card_handoff(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $_$
 SELECT CASE WHEN g.card_task_id IS NOT NULL AND g.session_id<>i.session_id THEN EXISTS (
  SELECT FROM manager_tasks k JOIN manager_sessions dst ON dst.task_id=k.id
  JOIN manager_sessions src ON src.id=k.source_chat_session_id JOIN manager_inputs original ON original.id=g.input_id
  JOIN manager_inputs first_input ON first_input.id=dst.initial_input_id JOIN manager_conversations c ON c.id=k.conversation_id
  JOIN manager_task_card_inputs b ON b.input_id=i.id AND b.task_id=k.id
  JOIN manager_task_card_editions ed ON (ed.task_id,ed.edition)=(b.task_id,b.edition)
  WHERE k.id=g.card_task_id AND k.card_edition=g.card_edition AND b.edition=g.card_edition AND ed.state<>'stopped'
    AND src.id=g.session_id AND dst.id=i.session_id AND i.workspace_id=g.workspace_id AND dst.workspace_id=g.workspace_id
    AND src.mode='chat' AND src.conversation_id=dst.conversation_id AND src.agent_id=dst.agent_id
    AND src.lifecycle='active' AND dst.lifecycle='active' AND c.lifecycle='active'
    AND src.stop_revision=g.stop_revision AND src.applied_stop_revision=g.stop_revision
    AND dst.stop_revision=0 AND dst.applied_stop_revision=0 AND g.status IN ('ready','failed')
    AND original.session_id=src.id AND first_input.session_id=dst.id AND manager_web_chat_allowed(c,i.submitted_by)
    AND original.submitted_by=i.submitted_by AND first_input.submitted_by=i.submitted_by
    AND first_input.admission_epoch=i.admission_epoch AND (original.chat_admission_snapshot IS NOT NULL OR original.admission_epoch=i.admission_epoch)
    AND manager_runtime_input_actor_allowed(original.id) AND manager_runtime_input_actor_allowed(first_input.id)
 ) ELSE manager_input_actor_before_task_cards(i.id) END
 FROM manager_inputs i LEFT JOIN platform_video_generations g ON g.id=i.video_generation_id WHERE i.id=$1;
$_$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_actor_before_web_card_comment(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $_$
 SELECT COALESCE(manager_admitted_card_handoff_input_live($1),manager_input_actor_before_card_handoff_admission($1));
$_$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_actor_allowed(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $_$
 SELECT CASE WHEN i.process_completion_id IS NULL THEN manager_input_actor_before_process_completion(i.id) ELSE EXISTS(
 SELECT FROM manager_process_completions p JOIN manager_turns t ON t.id=p.origin_turn_id
 JOIN manager_inputs src ON src.id=t.input_id
 JOIN manager_sessions s ON s.id=p.session_id JOIN platform_agents a ON a.id=s.agent_id
 WHERE p.process_id=i.process_completion_id AND p.session_id=i.session_id AND p.workspace_id=i.workspace_id
 AND src.seq<i.seq AND src.seq>s.stop_input_seq AND src.admission_epoch=i.admission_epoch
 AND s.lifecycle='active' AND s.card_released_at IS NULL AND s.stop_revision=s.applied_stop_revision
 AND manager_execution_epoch_matches(src.id,a.admission_epoch)
 AND src.submitted_by IS NOT DISTINCT FROM i.submitted_by AND src.channel_principal_id IS NOT DISTINCT FROM i.channel_principal_id
 AND src.channel_generation IS NOT DISTINCT FROM i.channel_generation AND src.trigger_event_id IS NOT DISTINCT FROM i.trigger_event_id
 AND src.web_group_member_epoch IS NOT DISTINCT FROM i.web_group_member_epoch
 AND src.delegated_from_input_id IS NOT DISTINCT FROM i.delegated_from_input_id
 AND src.card_handoff_id IS NOT DISTINCT FROM i.card_handoff_id
 AND NOT EXISTS(SELECT FROM manager_human_requests h WHERE h.id=src.human_request_id AND h.state='revised')
 AND manager_runtime_input_actor_allowed(src.id)
 AND (i.focus_task_id IS NULL OR EXISTS(
  SELECT FROM manager_task_card_inputs b JOIN manager_tasks k ON k.id=b.task_id
  JOIN manager_task_card_editions e ON (e.task_id,e.edition)=(k.id,k.card_edition)
  WHERE b.input_id=i.id AND b.task_id=i.focus_task_id AND b.edition=k.card_edition
  AND (i.status<>'queued' OR e.state IN ('working','awaiting_files','review'))
  AND ((s.mode='task' AND s.task_id=k.id) OR (s.mode='chat' AND k.source_chat_session_id=s.id AND NOT EXISTS(
   SELECT FROM manager_sessions ex WHERE ex.task_id=k.id AND ex.card_released_at IS NULL)))))
 ) END FROM manager_inputs i WHERE i.id=$1;
$_$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_input_admission_allowed(input_id uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $_$
 SELECT CASE WHEN i.process_completion_id IS NULL THEN manager_input_admission_before_process_completion(i.id)
 ELSE manager_input_actor_allowed(i.id) END FROM manager_inputs i WHERE i.id=$1;
$_$;
-- +goose StatementEnd

ALTER TABLE manager_triggers DROP COLUMN IF EXISTS schedule_failure_count;
ALTER TABLE manager_triggers DROP COLUMN IF EXISTS schedule_retry_at;
ALTER TABLE manager_task_card_handoffs DROP COLUMN IF EXISTS retry_at;
ALTER TABLE manager_channel_inbox DROP COLUMN IF EXISTS process_attempts;
