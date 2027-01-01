-- +goose Up
-- Platform owns workspace employee resource pool ceiling & separation-of-duties
-- policies; Manager owns ephemeral per-step capability leases for Swarm workers
-- and independent Reviewers. Event Hub executes this schema migration only.

CREATE TABLE platform_workspace_employee_resource_policies (
    workspace_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    skill_policy text NOT NULL DEFAULT 'all_workspace'
        CHECK (skill_policy IN ('all_workspace', 'allowlist', 'denylist')),
    skill_ids uuid[] NOT NULL DEFAULT '{}'::uuid[],
    plugin_policy text NOT NULL DEFAULT 'all_workspace'
        CHECK (plugin_policy IN ('all_workspace', 'allowlist', 'denylist')),
    plugin_tool_ceilings jsonb NOT NULL DEFAULT '{}'::jsonb,
    sandbox_policy jsonb NOT NULL DEFAULT '{"allow_ephemeral": true, "allowed_persistent_sandbox_ids": [], "default_access_mode": "rw"}'::jsonb,
    separation_of_duties jsonb NOT NULL DEFAULT '{"require_review_before_plugins": [], "require_human_gate_before_plugins": [], "allowed_reviewer_ids": []}'::jsonb,
    updated_by uuid REFERENCES platform_accounts(id) ON DELETE SET NULL,
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    PRIMARY KEY (workspace_id, agent_id),
    FOREIGN KEY (workspace_id, agent_id) REFERENCES platform_agents(workspace_id, id) ON DELETE CASCADE
);

CREATE TABLE manager_step_capability_leases (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    task_id uuid NOT NULL,
    step_run_id uuid NOT NULL,
    session_id uuid NOT NULL,
    granted_by_agent_id uuid NOT NULL,
    target_agent_id uuid NOT NULL,
    origin_input_id uuid,
    leased_skills jsonb NOT NULL DEFAULT '[]'::jsonb,
    leased_plugins jsonb NOT NULL DEFAULT '[]'::jsonb,
    builtin_profile text NOT NULL DEFAULT 'rw_full'
        CHECK (builtin_profile IN ('rw_full', 'rw_no_bash', 'ro_no_bash')),
    cli_scopes text[] NOT NULL DEFAULT '{}'::text[],
    synthesized_capabilities jsonb NOT NULL DEFAULT '{"packages":[]}'::jsonb,
    state text NOT NULL DEFAULT 'active'
        CHECK (state IN ('active', 'revoked', 'expired')),
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    revoked_at timestamp with time zone,
    FOREIGN KEY (workspace_id, task_id) REFERENCES manager_tasks(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, session_id) REFERENCES manager_sessions(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, granted_by_agent_id) REFERENCES platform_agents(workspace_id, id),
    FOREIGN KEY (workspace_id, target_agent_id) REFERENCES platform_agents(workspace_id, id)
);

CREATE UNIQUE INDEX manager_step_capability_leases_active_session_idx
    ON manager_step_capability_leases (session_id)
    WHERE state = 'active';

CREATE INDEX manager_step_capability_leases_task_idx
    ON manager_step_capability_leases (task_id, created_at DESC);

ALTER TABLE manager_task_step_runs
    ADD CONSTRAINT manager_task_step_runs_capability_lease_fkey
    FOREIGN KEY (capability_lease_id) REFERENCES manager_step_capability_leases(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE manager_task_step_runs
    DROP CONSTRAINT IF EXISTS manager_task_step_runs_capability_lease_fkey;

DROP TABLE IF EXISTS manager_step_capability_leases;
DROP TABLE IF EXISTS platform_workspace_employee_resource_policies;
