package repository

// Enumerate only group evidence owned by this employee. A DM is never a source.
// Freeze all distinct sources for the input, even if there are more than 100.
// Use the same live source checks as explicit policies before listing and reading.
const publicHistoryGrantsSQL = `
WITH audience AS MATERIALIZED (
 SELECT s.workspace_id,s.agent_id,s.id session_id,gs.sharing_version,manager_public_history_target(gs.input_id) target
 FROM manager_group_history_grant_sets gs JOIN manager_sessions s ON s.id=gs.session_id
 JOIN platform_agents a ON a.id=s.agent_id AND a.workspace_id=s.workspace_id
 WHERE gs.input_id=$1 AND a.group_sharing_mode='public' AND a.group_sharing_version=gs.sharing_version
)
INSERT INTO manager_group_history_grants(id,input_id,workspace_id,agent_id,session_id,grant_kind,policy_version,edge_ordinal,source_ref,target_ref)
SELECT gen_random_uuid(),$1,a.workspace_id,a.agent_id,a.session_id,'public',a.sharing_version,-2,r.ref,a.target
FROM audience a CROSS JOIN LATERAL (
 SELECT jsonb_build_object('kind','group','provider','web','workspace_id',a.workspace_id,'agent_id',a.agent_id,
  'identity_namespace','web_group_id','external_id',g.id,'group_epoch',g.admission_epoch,'agent_epoch',ga.admission_epoch) ref
 FROM platform_web_groups g JOIN platform_web_group_agents ga ON ga.group_id=g.id AND ga.workspace_id=g.workspace_id
 WHERE g.workspace_id=a.workspace_id AND ga.agent_id=a.agent_id AND g.status='active' AND ga.status='active'
 UNION ALL
 SELECT jsonb_build_object('kind','group','provider',b.provider,'workspace_id',a.workspace_id,'agent_id',a.agent_id,
  'id',x.id,'binding_id',b.id,'tenant_id',b.external_tenant_id,'identity_namespace','chat_id','external_id',x.external_chat_id,
  'identity_epoch',b.identity_epoch,'connection_generation',b.connection_generation,'config_revision',b.config_revision)
 FROM platform_channel_bindings b CROSS JOIN LATERAL (
  SELECT DISTINCT ON (external_chat_id) id,external_chat_id FROM (
   SELECT id,external_chat_id,0 priority FROM platform_channel_observed_chats
   WHERE binding_id=b.id AND identity_epoch=b.identity_epoch AND external_tenant_id=b.external_tenant_id
   UNION ALL
   SELECT id,external_chat_id,1 FROM platform_channel_group_candidates
   WHERE binding_id=b.id AND identity_epoch=b.identity_epoch AND external_tenant_id=b.external_tenant_id
    AND connection_generation=b.connection_generation AND config_revision=b.config_revision AND expires_at>now()
  ) evidence ORDER BY external_chat_id,priority
 ) x
 WHERE b.workspace_id=a.workspace_id AND b.agent_id=a.agent_id AND b.enabled AND b.provider IN ('feishu','wecom')
) r
WHERE a.target IS NOT NULL AND manager_history_source_allowed(r.ref,a.workspace_id,a.agent_id)
 AND NOT EXISTS (
  SELECT FROM manager_group_history_grants g WHERE g.input_id=$1 AND g.grant_kind='self'
   AND manager_sharing_scope_key(g.source_ref)=manager_sharing_scope_key(r.ref)
 )`
