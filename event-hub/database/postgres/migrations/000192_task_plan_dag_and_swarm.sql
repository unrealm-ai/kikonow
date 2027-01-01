-- +goose Up
-- Manager owns versioned task card Plan DAGs (v1 -> v2 -> v3), concurrent
-- Agent Swarm / Reviewer step runs, and bounded AI Employee Orchestrator Wake
-- admission. Event Hub executes this schema migration only.

ALTER TABLE manager_tasks
    ADD COLUMN auto_wake_count integer NOT NULL DEFAULT 0 CHECK (auto_wake_count >= 0),
    ADD COLUMN auto_wake_budget integer NOT NULL DEFAULT 15 CHECK (auto_wake_budget >= 0 AND auto_wake_budget <= 200);

ALTER TABLE manager_sessions
    ADD COLUMN session_role text NOT NULL DEFAULT 'ordinary'
        CHECK (session_role IN ('ordinary', 'swarm_worker', 'reviewer')),
    ADD COLUMN step_run_id uuid;

DROP INDEX manager_sessions_current_task;

CREATE UNIQUE INDEX manager_sessions_current_task
    ON manager_sessions (task_id)
    WHERE card_released_at IS NULL AND session_role = 'ordinary';

CREATE UNIQUE INDEX manager_sessions_step_run_idx
    ON manager_sessions (step_run_id)
    WHERE step_run_id IS NOT NULL;

ALTER TABLE manager_inputs
    DROP CONSTRAINT manager_inputs_source_kind_check,
    ADD CONSTRAINT manager_inputs_source_kind_check CHECK (
        source_kind IN (
            'user',
            'task_report',
            'task_result',
            'system',
            'human_confirmation',
            'work_item_assignment',
            'work_item_result',
            'work_item_amendment',
            'orchestrator_wake'
        )
    ),
    ADD COLUMN channel_silent boolean NOT NULL DEFAULT false,
    ADD COLUMN orchestrator_wake_batch_id uuid,
    ADD CONSTRAINT manager_orchestrator_wake_input CHECK (
        source_kind <> 'orchestrator_wake'
        OR (focus_task_id IS NOT NULL AND trigger_agent_loop AND delivery_mode = 'queue')
    );

CREATE TABLE manager_task_plan_versions (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    task_id uuid NOT NULL,
    edition integer NOT NULL CHECK (edition > 0),
    plan_version integer NOT NULL CHECK (plan_version > 0),
    parent_version integer CHECK (parent_version IS NULL OR parent_version >= 0),
    change_reason text NOT NULL DEFAULT '' CHECK (length(change_reason) <= 500),
    summary text NOT NULL DEFAULT '' CHECK (length(summary) <= 400),
    created_by_turn_id uuid,
    snapshot jsonb NOT NULL DEFAULT '{}'::jsonb,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, task_id) REFERENCES manager_tasks(workspace_id, id) ON DELETE CASCADE,
    UNIQUE (task_id, edition, plan_version)
);

CREATE INDEX manager_task_plan_versions_task_idx
    ON manager_task_plan_versions (task_id, edition, plan_version DESC);

CREATE TABLE manager_task_plan_nodes (
    id uuid PRIMARY KEY,
    plan_version_id uuid NOT NULL REFERENCES manager_task_plan_versions(id) ON DELETE CASCADE,
    node_key text NOT NULL CHECK (node_key ~ '^[a-zA-Z0-9_-]{1,64}$'),
    title text NOT NULL CHECK (title <> '' AND length(title) <= 120),
    node_kind text NOT NULL DEFAULT 'swarm_agent'
        CHECK (node_kind IN ('swarm_agent', 'employee_review', 'human_gate', 'planned_wave')),
    worker_archetype text NOT NULL DEFAULT '' CHECK (length(worker_archetype) <= 64),
    target_employee_id uuid,
    status text NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'ready', 'running', 'passed', 'rejected', 'blocked', 'waiting_human', 'skipped', 'canceled')),
    sandbox_policy jsonb NOT NULL DEFAULT '{}'::jsonb,
    capability_lease_spec jsonb NOT NULL DEFAULT '{}'::jsonb,
    ordinal integer NOT NULL DEFAULT 0 CHECK (ordinal >= 0),
    UNIQUE (plan_version_id, node_key)
);

CREATE TABLE manager_task_plan_edges (
    plan_version_id uuid NOT NULL REFERENCES manager_task_plan_versions(id) ON DELETE CASCADE,
    from_node_key text NOT NULL CHECK (from_node_key ~ '^[a-zA-Z0-9_-]{1,64}$'),
    to_node_key text NOT NULL CHECK (to_node_key ~ '^[a-zA-Z0-9_-]{1,64}$'),
    edge_kind text NOT NULL DEFAULT 'depends_on' CHECK (edge_kind IN ('depends_on', 'reject_return')),
    PRIMARY KEY (plan_version_id, from_node_key, to_node_key, edge_kind),
    CHECK (from_node_key <> to_node_key),
    FOREIGN KEY (plan_version_id, from_node_key) REFERENCES manager_task_plan_nodes(plan_version_id, node_key) ON DELETE CASCADE,
    FOREIGN KEY (plan_version_id, to_node_key) REFERENCES manager_task_plan_nodes(plan_version_id, node_key) ON DELETE CASCADE
);

CREATE TABLE manager_task_step_runs (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    task_id uuid NOT NULL,
    edition integer NOT NULL CHECK (edition > 0),
    plan_version integer NOT NULL CHECK (plan_version > 0),
    node_key text NOT NULL CHECK (node_key ~ '^[a-zA-Z0-9_-]{1,64}$'),
    attempt integer NOT NULL CHECK (attempt > 0),
    session_role text NOT NULL DEFAULT 'swarm_worker' CHECK (session_role IN ('swarm_worker', 'reviewer')),
    worker_archetype text NOT NULL DEFAULT '' CHECK (length(worker_archetype) <= 64),
    agent_id uuid NOT NULL,
    session_id uuid,
    sandbox_id uuid,
    sandbox_attachment_id uuid REFERENCES manager_sandbox_attachments(id) ON DELETE SET NULL,
    capability_lease_id uuid,
    batch_id uuid,
    status text NOT NULL DEFAULT 'running'
        CHECK (status IN ('running', 'passed', 'rejected', 'blocked', 'failed', 'canceled')),
    output_summary text NOT NULL DEFAULT '' CHECK (length(output_summary) <= 8000),
    output_artifacts jsonb NOT NULL DEFAULT '[]'::jsonb,
    git_branch text NOT NULL DEFAULT '' CHECK (length(git_branch) <= 256),
    git_commit text NOT NULL DEFAULT '' CHECK (length(git_commit) <= 128),
    blocker_code text NOT NULL DEFAULT '' CHECK (length(blocker_code) <= 64),
    blocker_detail text NOT NULL DEFAULT '' CHECK (length(blocker_detail) <= 4000),
    review_verdict text NOT NULL DEFAULT '' CHECK (review_verdict IN ('', 'approved', 'rejected')),
    review_comments jsonb NOT NULL DEFAULT '[]'::jsonb,
    human_request_id uuid REFERENCES manager_human_requests(id) ON DELETE SET NULL,
    started_at timestamp with time zone NOT NULL DEFAULT now(),
    finished_at timestamp with time zone,
    FOREIGN KEY (workspace_id, task_id) REFERENCES manager_tasks(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, agent_id) REFERENCES platform_agents(workspace_id, id),
    FOREIGN KEY (workspace_id, session_id) REFERENCES manager_sessions(workspace_id, id) ON DELETE SET NULL,
    FOREIGN KEY (workspace_id, sandbox_id) REFERENCES manager_conversation_sandboxes(workspace_id, id) ON DELETE SET NULL,
    UNIQUE (task_id, edition, node_key, attempt)
);

CREATE INDEX manager_task_step_runs_task_idx
    ON manager_task_step_runs (task_id, edition, started_at DESC, id DESC);

CREATE INDEX manager_task_step_runs_session_idx
    ON manager_task_step_runs (session_id)
    WHERE session_id IS NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_admitted_chat_source(input_id uuid) RETURNS uuid
    LANGUAGE plpgsql STABLE
    AS $_$
DECLARE root uuid;
BEGIN
 WITH RECURSIVE chain AS (
  SELECT i.id,i.session_id,i.workspace_id,i.seq,i.submitted_by,i.channel_principal_id,i.channel_generation,
   i.chat_admission_snapshot IS NOT NULL AS admitted,i.human_request_id,i.process_completion_id,i.video_generation_id,
   i.source_kind,i.focus_task_id,0 AS depth
  FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id WHERE i.id=$1 AND s.mode='chat'
  UNION ALL
  SELECT src.id,src.session_id,src.workspace_id,src.seq,src.submitted_by,src.channel_principal_id,src.channel_generation,
   src.chat_admission_snapshot IS NOT NULL,src.human_request_id,src.process_completion_id,src.video_generation_id,
   src.source_kind,src.focus_task_id,chain.depth+1
  FROM chain JOIN LATERAL (
   SELECT h.authority_input_id AS id FROM manager_human_requests h WHERE h.id=chain.human_request_id
    AND h.resume_input_id=chain.id AND h.session_id=chain.session_id AND h.workspace_id=chain.workspace_id AND h.state IN ('approved','revised')
   UNION ALL
   SELECT turn.input_id FROM manager_process_completions p JOIN manager_turns turn ON turn.id=p.origin_turn_id AND turn.session_id=p.session_id
    WHERE p.process_id=chain.process_completion_id AND p.session_id=chain.session_id AND p.workspace_id=chain.workspace_id
   UNION ALL
   SELECT v.input_id FROM platform_video_generations v WHERE v.id=chain.video_generation_id
    AND v.session_id=chain.session_id AND v.workspace_id=chain.workspace_id AND v.status IN ('ready','failed')
   UNION ALL
   SELECT k.source_chat_input_id FROM manager_tasks k WHERE chain.source_kind='orchestrator_wake'
    AND k.id=chain.focus_task_id AND k.source_chat_session_id=chain.session_id AND k.workspace_id=chain.workspace_id
    AND k.source_chat_input_id IS NOT NULL
  ) origin ON NOT chain.admitted AND chain.depth<16
  JOIN manager_inputs src ON src.id=origin.id AND src.session_id=chain.session_id AND src.workspace_id=chain.workspace_id
   AND src.seq<chain.seq AND src.submitted_by IS NOT DISTINCT FROM chain.submitted_by
   AND src.channel_principal_id IS NOT DISTINCT FROM chain.channel_principal_id
   AND src.channel_generation IS NOT DISTINCT FROM chain.channel_generation
 )
 SELECT id INTO root FROM chain WHERE admitted ORDER BY depth LIMIT 1;
 RETURN root;
END;
$_$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_admitted_chat_source(input_id uuid) RETURNS uuid
    LANGUAGE plpgsql STABLE
    AS $_$
DECLARE root uuid;
BEGIN
 WITH RECURSIVE chain AS (
  SELECT i.id,i.session_id,i.workspace_id,i.seq,i.submitted_by,i.channel_principal_id,i.channel_generation,
   i.chat_admission_snapshot IS NOT NULL AS admitted,i.human_request_id,i.process_completion_id,i.video_generation_id,0 AS depth
  FROM manager_inputs i JOIN manager_sessions s ON s.id=i.session_id WHERE i.id=$1 AND s.mode='chat'
  UNION ALL
  SELECT src.id,src.session_id,src.workspace_id,src.seq,src.submitted_by,src.channel_principal_id,src.channel_generation,
   src.chat_admission_snapshot IS NOT NULL,src.human_request_id,src.process_completion_id,src.video_generation_id,chain.depth+1
  FROM chain JOIN LATERAL (
   SELECT h.authority_input_id AS id FROM manager_human_requests h WHERE h.id=chain.human_request_id
    AND h.resume_input_id=chain.id AND h.session_id=chain.session_id AND h.workspace_id=chain.workspace_id AND h.state IN ('approved','revised')
   UNION ALL
   SELECT turn.input_id FROM manager_process_completions p JOIN manager_turns turn ON turn.id=p.origin_turn_id AND turn.session_id=p.session_id
    WHERE p.process_id=chain.process_completion_id AND p.session_id=chain.session_id AND p.workspace_id=chain.workspace_id
   UNION ALL
   SELECT v.input_id FROM platform_video_generations v WHERE v.id=chain.video_generation_id
    AND v.session_id=chain.session_id AND v.workspace_id=chain.workspace_id AND v.status IN ('ready','failed')
  ) origin ON NOT chain.admitted AND chain.depth<16
  JOIN manager_inputs src ON src.id=origin.id AND src.session_id=chain.session_id AND src.workspace_id=chain.workspace_id
   AND src.seq<chain.seq AND src.submitted_by IS NOT DISTINCT FROM chain.submitted_by
   AND src.channel_principal_id IS NOT DISTINCT FROM chain.channel_principal_id
   AND src.channel_generation IS NOT DISTINCT FROM chain.channel_generation
 )
 SELECT id INTO root FROM chain WHERE admitted ORDER BY depth LIMIT 1;
 RETURN root;
END;
$_$;
-- +goose StatementEnd

DROP TABLE manager_task_step_runs;
DROP TABLE manager_task_plan_edges;
DROP TABLE manager_task_plan_nodes;
DROP TABLE manager_task_plan_versions;

DELETE FROM manager_inputs WHERE source_kind = 'orchestrator_wake';

ALTER TABLE manager_inputs
    DROP CONSTRAINT manager_orchestrator_wake_input,
    DROP COLUMN orchestrator_wake_batch_id,
    DROP COLUMN channel_silent,
    DROP CONSTRAINT manager_inputs_source_kind_check,
    ADD CONSTRAINT manager_inputs_source_kind_check CHECK (
        source_kind IN (
            'user',
            'task_report',
            'task_result',
            'system',
            'human_confirmation',
            'work_item_assignment',
            'work_item_result',
            'work_item_amendment'
        )
    );

DROP INDEX manager_sessions_step_run_idx;
DROP INDEX manager_sessions_current_task;

DELETE FROM manager_sessions WHERE session_role <> 'ordinary';

ALTER TABLE manager_sessions
    DROP COLUMN step_run_id,
    DROP COLUMN session_role;

CREATE UNIQUE INDEX manager_sessions_current_task
    ON manager_sessions (task_id)
    WHERE card_released_at IS NULL;

ALTER TABLE manager_tasks
    DROP COLUMN auto_wake_budget,
    DROP COLUMN auto_wake_count;
