-- +goose Up
ALTER TABLE platform_agents
 ADD COLUMN group_sharing_mode text NOT NULL DEFAULT 'public' CHECK (group_sharing_mode IN ('public','custom','isolated')),
 ADD COLUMN group_sharing_version bigint NOT NULL DEFAULT 1 CHECK (group_sharing_version>0);
-- Even disabled rules represent an existing administrator decision.
UPDATE platform_agents a SET group_sharing_mode='custom'
WHERE EXISTS (SELECT FROM platform_group_sharing_policies p WHERE p.workspace_id=a.workspace_id AND p.agent_id=a.id);

CREATE TABLE platform_group_sharing_mode_events (
 workspace_id uuid NOT NULL, agent_id uuid NOT NULL, version bigint NOT NULL CHECK (version>1),
 actor_id uuid NOT NULL, mode text NOT NULL CHECK (mode IN ('public','custom','isolated')),
 created_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(workspace_id,agent_id,version)
);

ALTER TABLE manager_group_history_grant_sets ADD COLUMN sharing_version bigint NOT NULL DEFAULT 1;
ALTER TABLE manager_group_history_grants
 DROP CONSTRAINT manager_group_history_grants_grant_kind_check,
 DROP CONSTRAINT manager_group_history_grants_check,
 ADD CONSTRAINT manager_group_history_grants_check CHECK (
 (grant_kind='policy' AND policy_id IS NOT NULL AND policy_version>0 AND edge_ordinal>=0) OR
 (grant_kind='self' AND policy_id IS NULL AND policy_version=0 AND edge_ordinal=-1 AND source_ref=target_ref) OR
 (grant_kind='public' AND policy_id IS NULL AND policy_version>0 AND edge_ordinal=-2 AND source_ref @> '{"kind":"group"}'));

-- Group admission and history sources share the employee's group-list rule.
-- User membership and user lists are checked separately on the receiving side.
-- +goose StatementBegin
CREATE FUNCTION platform_group_access_allowed(policy jsonb, chat text) RETURNS boolean LANGUAGE sql IMMUTABLE AS $$
 SELECT NOT COALESCE(policy->'deny_chat_ids','[]'::jsonb) ? chat
 AND (jsonb_array_length(COALESCE(policy->'allow_chat_ids','[]'::jsonb))=0 OR COALESCE(policy->'allow_chat_ids','[]'::jsonb) ? chat);
$$;

CREATE OR REPLACE FUNCTION manager_channel_actor_policy_allowed(principal uuid, conversation uuid, generation bigint) RETURNS boolean
 LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT 1 FROM manager_channel_principals p JOIN platform_channel_bindings b ON b.id=p.binding_id JOIN manager_conversations c ON c.channel_binding_id=b.id
 WHERE p.id=principal AND c.id=conversation AND p.workspace_id=c.workspace_id AND b.workspace_id=c.workspace_id AND b.agent_id=c.agent_id
 AND b.enabled AND (b.provider='feishu' OR b.identity_verified_generation=b.connection_generation) AND b.connection_generation=generation AND b.identity_epoch=p.identity_epoch AND c.channel_identity_epoch=b.identity_epoch AND c.channel_tenant_id=p.external_tenant_id AND (b.external_tenant_id<>'' AND b.external_tenant_id=p.external_tenant_id)
 AND platform_channel_actor_access_allowed(b.id,b.access,p.external_user_id,c.channel_chat_type='group')
 AND (c.channel_chat_type='direct' OR platform_group_access_allowed(b.access,c.external_chat_id))
 AND (c.channel_chat_type='group' OR c.channel_created_by=p.id));
$$;

CREATE OR REPLACE FUNCTION platform_web_group_agent_allowed(workspace uuid, group_id uuid, agent uuid, actor uuid) RETURNS boolean
 LANGUAGE sql STABLE AS $$
 SELECT platform_web_group_member_allowed($1,$2,$4) AND EXISTS(
 SELECT 1 FROM platform_web_group_agents ga JOIN platform_agents a ON a.id=ga.agent_id AND a.workspace_id=ga.workspace_id
 CROSS JOIN LATERAL (SELECT platform_agent_usage_projection(a.usage_config,'web',NULL,0)->'access' AS access) p
 WHERE ga.group_id=$2 AND ga.workspace_id=$1 AND ga.agent_id=$3 AND ga.status='active' AND a.enabled
 AND NOT (p.access->'deny_ids' ? $4::text) AND ((p.access->>'group_members_enabled')::boolean OR p.access->>'mode'='all' OR p.access->'allow_ids' ? $4::text)
 AND platform_group_access_allowed(p.access,$2::text));
$$;

CREATE FUNCTION manager_history_source_allowed(ref jsonb, workspace uuid, agent uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT ref->>'kind'='group' AND manager_sharing_ref_current(ref,workspace,agent) AND CASE
 WHEN ref->>'provider'='web' THEN EXISTS(
  SELECT FROM platform_agents a WHERE a.workspace_id=workspace AND a.id=agent
  AND platform_group_access_allowed(platform_agent_usage_projection(a.usage_config,'web',NULL,0)->'access',ref->>'external_id'))
 WHEN ref->>'provider' IN ('feishu','wecom') THEN EXISTS(
  SELECT FROM platform_channel_bindings b WHERE b.workspace_id=workspace AND b.agent_id=agent
  AND b.provider=ref->>'provider' AND b.id::text=ref->>'binding_id'
  AND platform_group_access_allowed(b.access,ref->>'external_id'))
 ELSE false END;
$$;
-- +goose StatementEnd

-- Public recipients are the live conversation, never a directory selection.
-- A direct callback identifies the recipient without granting access to any DM.
-- +goose StatementBegin
CREATE FUNCTION manager_public_history_target(input uuid) RETURNS jsonb LANGUAGE sql STABLE AS $$
 SELECT jsonb_build_object('workspace_id',s.workspace_id,'agent_id',s.agent_id) ||
 CASE WHEN c.web_group_id IS NOT NULL THEN
  jsonb_build_object('kind','group','provider','web','identity_namespace','web_group_id',
   'external_id',c.web_group_id,'group_epoch',c.web_group_epoch,'agent_epoch',c.web_group_agent_epoch)
 WHEN c.channel_binding_id IS NULL AND i.submitted_by=c.created_by AND (c.web_user_id IS NULL OR c.web_user_id=i.submitted_by) THEN
  jsonb_build_object('kind','user','provider','web','external_id',i.submitted_by)
 WHEN b.enabled AND b.external_tenant_id=c.channel_tenant_id AND b.identity_epoch=c.channel_identity_epoch
  AND (b.provider='feishu' OR b.identity_verified_generation=b.connection_generation) THEN
  jsonb_build_object('provider',b.provider,'binding_id',b.id,'tenant_id',b.external_tenant_id,
   'identity_epoch',b.identity_epoch,'connection_generation',b.connection_generation,'config_revision',b.config_revision) ||
  CASE WHEN c.channel_chat_type='group' THEN
   jsonb_build_object('kind','group','identity_namespace','chat_id','external_id',c.external_chat_id)
  WHEN c.channel_chat_type='direct' AND c.channel_created_by=p.id AND p.binding_id=b.id
   AND p.provider=b.provider AND p.identity_epoch=b.identity_epoch AND p.external_tenant_id=b.external_tenant_id
   AND i.channel_generation=b.connection_generation THEN
   jsonb_build_object('kind','user','identity_namespace','callback_user_id','external_id',p.external_user_id)
  END
 END
 FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id
 JOIN manager_conversations c ON c.id=s.conversation_id AND c.workspace_id=s.workspace_id AND c.agent_id=s.agent_id
 LEFT JOIN platform_channel_bindings b ON b.id=c.channel_binding_id AND b.workspace_id=s.workspace_id AND b.agent_id=s.agent_id
 LEFT JOIN manager_channel_principals p ON p.id=i.channel_principal_id AND p.workspace_id=s.workspace_id
 WHERE i.id=input AND i.source_kind='user' AND (s.mode='task' OR manager_ordinary_chat_source(i.id))
 AND s.trigger_id IS NULL AND s.task_space_id IS NULL AND c.lifecycle='active' AND NOT c.workspace_mcp;
$$;
-- +goose StatementEnd

-- Check the live assignment and public audience once per list. Single-grant
-- reads use the same predicate with the grant key to avoid enumerating groups.
-- +goose StatementBegin
CREATE FUNCTION manager_allowed_history_grants(input_key uuid,grant_key uuid)
RETURNS SETOF manager_group_history_grants LANGUAGE sql STABLE AS $$
 WITH live AS MATERIALIZED (
  SELECT s.workspace_id,s.agent_id,s.id session_id,i.id input_id,a.group_sharing_mode mode,gs.sharing_version,
   gs.sharing_version=a.group_sharing_version current_version,
   CASE WHEN a.group_sharing_mode='public' THEN manager_public_history_target(i.id) END target
  FROM manager_group_history_grant_sets gs JOIN manager_inputs i ON i.id=gs.input_id
  JOIN manager_sessions s ON s.id=gs.session_id AND i.session_id=s.id
  JOIN platform_agents a ON a.id=s.agent_id AND a.workspace_id=s.workspace_id
  JOIN manager_turns t ON t.id=s.active_turn_id AND t.input_id=i.id
  WHERE gs.input_id=input_key AND s.engine_id=gs.engine_id AND s.assignment_id=gs.assignment_id AND s.generation=gs.generation
  AND t.assignment_id=s.assignment_id AND t.generation=s.generation AND t.status='running' AND i.status='started' AND i.turn_id=t.id
  AND s.lifecycle='active' AND s.stop_revision=s.applied_stop_revision AND manager_input_actor_allowed(i.id)
 ), audience AS MATERIALIZED (
  SELECT l.*,CASE WHEN l.target->>'kind'='user' AND l.target->>'provider'<>'web' THEN true
   WHEN l.target IS NOT NULL THEN manager_sharing_ref_current(l.target,l.workspace_id,l.agent_id) ELSE false END target_current
  FROM live l
 )
 SELECT g.* FROM audience a JOIN manager_group_history_grants g ON g.input_id=a.input_id AND g.session_id=a.session_id
 LEFT JOIN platform_group_sharing_policies p ON p.id=g.policy_id LEFT JOIN platform_group_sharing_edges e ON e.policy_id=p.id AND e.ordinal=g.edge_ordinal
 WHERE g.input_id=input_key AND (grant_key IS NULL OR g.id=grant_key) AND g.workspace_id=a.workspace_id AND g.agent_id=a.agent_id
 AND manager_history_source_allowed(g.source_ref,g.workspace_id,g.agent_id)
 AND CASE g.grant_kind
 WHEN 'self' THEN g.source_ref=g.target_ref AND manager_sharing_target_matches(g.input_id,g.target_ref)
 WHEN 'policy' THEN a.mode='custom' AND a.current_version
  AND p.workspace_id=g.workspace_id AND p.agent_id=g.agent_id AND p.enabled AND p.version=g.policy_version
  AND e.source_ref=g.source_ref AND e.target_ref=g.target_ref AND manager_sharing_target_matches(g.input_id,g.target_ref)
 WHEN 'public' THEN a.mode='public' AND a.current_version AND g.policy_version=a.sharing_version
  AND g.source_ref->>'provider' IN ('web','feishu','wecom') AND g.target_ref=a.target AND a.target_current
 ELSE false END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_shared_history_grant_allowed(grant_id uuid) RETURNS boolean LANGUAGE sql STABLE AS $$
 SELECT EXISTS(SELECT FROM manager_allowed_history_grants(
  (SELECT input_id FROM manager_group_history_grants WHERE id=grant_id),grant_id));
$$;
-- +goose StatementEnd

-- +goose Down
-- Never restore the old policy-only checker over live public/isolated settings.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'Group sharing authority requires a forward migration'; END $$;
-- +goose StatementEnd
