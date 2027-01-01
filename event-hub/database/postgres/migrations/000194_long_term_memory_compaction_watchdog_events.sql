-- +goose Up
-- Phase 4: Employee long-term memory (episodic / org / task_card), cross-harness
-- compaction checkpoints, proactive watchdog deadlines/reminders, and workspace
-- business event conditional routing.
-- Note: platform_model_profiles.context_window was already added in 000184_model_context_window.sql.

CREATE TABLE manager_employee_memories (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    memory_kind text NOT NULL CHECK (memory_kind IN ('episodic', 'org', 'task_card')),
    subject_key text NOT NULL DEFAULT '' CHECK (length(subject_key) <= 160),
    title text NOT NULL CHECK (title <> '' AND length(title) <= 200),
    content text NOT NULL CHECK (content <> '' AND length(content) <= 8000),
    structured_facts jsonb NOT NULL DEFAULT '{}'::jsonb,
    source_ref jsonb NOT NULL DEFAULT '{}'::jsonb,
    confidence numeric(4,3) NOT NULL DEFAULT 0.800 CHECK (confidence >= 0 AND confidence <= 1),
    valid_until timestamp with time zone,
    search_text tsvector GENERATED ALWAYS AS (
        to_tsvector('simple', coalesce(title, '') || ' ' || coalesce(content, '') || ' ' || coalesce(subject_key, ''))
    ) STORED,
    created_by uuid REFERENCES platform_accounts(id) ON DELETE SET NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, agent_id) REFERENCES platform_agents(workspace_id, id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX manager_employee_memories_subject_uniq
    ON manager_employee_memories (workspace_id, agent_id, memory_kind, subject_key)
    WHERE subject_key <> '';

CREATE INDEX manager_employee_memories_lookup_idx
    ON manager_employee_memories (workspace_id, agent_id, memory_kind, updated_at DESC);

CREATE INDEX manager_employee_memories_search_idx
    ON manager_employee_memories USING gin (search_text);

CREATE TABLE manager_session_compaction_checkpoints (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    session_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    harness text NOT NULL DEFAULT 'pi' CHECK (length(harness) <= 64),
    turn_count integer NOT NULL DEFAULT 0 CHECK (turn_count >= 0),
    estimated_tokens integer NOT NULL DEFAULT 0 CHECK (estimated_tokens >= 0),
    context_window integer NOT NULL DEFAULT 200000 CHECK (context_window > 0),
    summary text NOT NULL CHECK (summary <> '' AND length(summary) <= 16000),
    preserved_task_cards jsonb NOT NULL DEFAULT '[]'::jsonb,
    extracted_memory_ids uuid[] NOT NULL DEFAULT '{}'::uuid[],
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, session_id) REFERENCES manager_sessions(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, agent_id) REFERENCES platform_agents(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX manager_session_compaction_checkpoints_session_idx
    ON manager_session_compaction_checkpoints (session_id, created_at DESC, id DESC);

ALTER TABLE manager_task_step_runs
    ADD COLUMN timeout_seconds integer NOT NULL DEFAULT 1800 CHECK (timeout_seconds > 0 AND timeout_seconds <= 86400),
    ADD COLUMN watchdog_notified_at timestamp with time zone;

ALTER TABLE manager_human_requests
    ADD COLUMN expires_at timestamp with time zone,
    ADD COLUMN reminder_interval_seconds integer CHECK (reminder_interval_seconds IS NULL OR reminder_interval_seconds >= 60),
    ADD COLUMN last_reminded_at timestamp with time zone,
    ADD COLUMN reminder_count integer NOT NULL DEFAULT 0 CHECK (reminder_count >= 0),
    ADD COLUMN escalation_candidate_id text NOT NULL DEFAULT '' CHECK (length(escalation_candidate_id) <= 160);

ALTER TABLE manager_tasks
    ADD COLUMN due_at timestamp with time zone,
    ADD COLUMN due_notified_at timestamp with time zone;

CREATE TABLE manager_workspace_event_routes (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES platform_workspaces(id) ON DELETE CASCADE,
    name text NOT NULL CHECK (name <> '' AND length(name) <= 120),
    source_kind text NOT NULL DEFAULT 'custom'
        CHECK (source_kind IN ('webhook', 'github', 'gitlab', 'feishu', 'dingtalk', 'custom')),
    event_type text NOT NULL DEFAULT '' CHECK (length(event_type) <= 120),
    match_rules jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(match_rules) = 'array'),
    target_agent_id uuid NOT NULL,
    prompt_template text NOT NULL DEFAULT '' CHECK (length(prompt_template) <= 4000),
    secret_hash text NOT NULL DEFAULT '' CHECK (length(secret_hash) <= 128),
    enabled boolean NOT NULL DEFAULT true,
    created_by uuid REFERENCES platform_accounts(id) ON DELETE SET NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, target_agent_id) REFERENCES platform_agents(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX manager_workspace_event_routes_ws_idx
    ON manager_workspace_event_routes (workspace_id, enabled, created_at DESC);

CREATE TABLE manager_workspace_event_deliveries (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES platform_workspaces(id) ON DELETE CASCADE,
    route_id uuid REFERENCES manager_workspace_event_routes(id) ON DELETE SET NULL,
    external_event_id text NOT NULL DEFAULT '' CHECK (length(external_event_id) <= 160),
    source_kind text NOT NULL DEFAULT 'custom' CHECK (length(source_kind) <= 64),
    event_type text NOT NULL DEFAULT '' CHECK (length(event_type) <= 120),
    payload jsonb NOT NULL DEFAULT '{}'::jsonb,
    status text NOT NULL CHECK (status IN ('accepted', 'matched', 'unmatched', 'failed')),
    dispatched_session_id uuid REFERENCES manager_sessions(id) ON DELETE SET NULL,
    dispatched_input_id uuid REFERENCES manager_inputs(id) ON DELETE SET NULL,
    error_message text NOT NULL DEFAULT '' CHECK (length(error_message) <= 1000),
    received_at timestamp with time zone NOT NULL DEFAULT now()
);

CREATE INDEX manager_workspace_event_deliveries_ws_idx
    ON manager_workspace_event_deliveries (workspace_id, received_at DESC, id DESC);

-- +goose Down
DROP TABLE IF EXISTS manager_workspace_event_deliveries;
DROP TABLE IF EXISTS manager_workspace_event_routes;

ALTER TABLE manager_tasks
    DROP COLUMN IF EXISTS due_notified_at,
    DROP COLUMN IF EXISTS due_at;

ALTER TABLE manager_human_requests
    DROP COLUMN IF EXISTS escalation_candidate_id,
    DROP COLUMN IF EXISTS reminder_count,
    DROP COLUMN IF EXISTS last_reminded_at,
    DROP COLUMN IF EXISTS reminder_interval_seconds,
    DROP COLUMN IF EXISTS expires_at;

ALTER TABLE manager_task_step_runs
    DROP COLUMN IF EXISTS watchdog_notified_at,
    DROP COLUMN IF EXISTS timeout_seconds;

DROP TABLE IF EXISTS manager_session_compaction_checkpoints;
DROP TABLE IF EXISTS manager_employee_memories;
