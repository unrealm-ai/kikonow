-- +goose Up
-- Manager owns workspace sandbox templates, decoupled workspace sandboxes
-- (ephemeral and persistent), and cross-employee/multi-session sandbox
-- attachments (rw/ro access mode, git worktree / directory lock isolation).
-- Event Hub executes this schema migration only.

CREATE TABLE manager_sandbox_templates (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES platform_workspaces(id) ON DELETE CASCADE,
    name text NOT NULL CHECK (name <> '' AND length(name) <= 120),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 1000),
    image_ref text NOT NULL DEFAULT '' CHECK (length(image_ref) <= 512),
    memory_mb integer NOT NULL DEFAULT 2048 CHECK (memory_mb >= 256 AND memory_mb <= 65536),
    pids_limit integer NOT NULL DEFAULT 256 CHECK (pids_limit >= 32 AND pids_limit <= 4096),
    network_policy text NOT NULL DEFAULT 'private' CHECK (network_policy IN ('private', 'none')),
    created_by uuid REFERENCES platform_accounts(id) ON DELETE SET NULL,
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    updated_at timestamp with time zone NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, name),
    UNIQUE (workspace_id, id)
);

CREATE INDEX manager_sandbox_templates_workspace_idx
    ON manager_sandbox_templates (workspace_id, created_at DESC, id DESC);

ALTER TABLE manager_conversation_sandboxes
    ADD CONSTRAINT manager_conversation_sandboxes_workspace_id_id_key UNIQUE (workspace_id, id),
    ALTER COLUMN manager_engine_id DROP NOT NULL,
    ALTER COLUMN host_id DROP NOT NULL,
    ADD COLUMN pool_managed boolean NOT NULL DEFAULT false,
    ADD COLUMN name text NOT NULL DEFAULT '' CHECK (length(name) <= 120),
    ADD COLUMN lifecycle_kind text NOT NULL DEFAULT 'persistent'
        CHECK (lifecycle_kind IN ('ephemeral', 'persistent')),
    ADD COLUMN repo_kind text NOT NULL DEFAULT 'plain'
        CHECK (repo_kind IN ('plain', 'git')),
    ADD COLUMN template_id uuid,
    ADD COLUMN keep_alive boolean NOT NULL DEFAULT false,
    ADD COLUMN idle_ttl_seconds integer
        CHECK (idle_ttl_seconds IS NULL OR (idle_ttl_seconds >= 60 AND idle_ttl_seconds <= 2592000)),
    ADD COLUMN lifecycle text NOT NULL DEFAULT 'active'
        CHECK (lifecycle IN ('active', 'archived', 'destroyed')),
    ADD COLUMN created_by uuid REFERENCES platform_accounts(id) ON DELETE SET NULL,
    ADD COLUMN destroyed_at timestamp with time zone,
    ADD CONSTRAINT manager_conversation_sandboxes_template_fkey
        FOREIGN KEY (workspace_id, template_id)
        REFERENCES manager_sandbox_templates(workspace_id, id)
        ON DELETE SET NULL (template_id),
    DROP CONSTRAINT manager_sandbox_owner,
    ADD CONSTRAINT manager_sandbox_owner CHECK (
        (NOT pool_managed AND (
            (conversation_id IS NOT NULL AND task_id IS NULL AND session_id IS NULL)
            OR (conversation_id IS NULL AND (session_id IS NOT NULL OR task_id IS NOT NULL))
        ))
        OR (pool_managed AND conversation_id IS NULL AND task_id IS NULL AND session_id IS NULL)
    ),
    ADD CONSTRAINT manager_sandbox_engine_required CHECK (
        pool_managed OR (manager_engine_id IS NOT NULL AND host_id IS NOT NULL)
    ),
    ADD CONSTRAINT manager_sandbox_engine_pair CHECK (
        (manager_engine_id IS NULL) = (host_id IS NULL)
    ),
    ADD CONSTRAINT manager_sandbox_ephemeral_keep_alive CHECK (
        NOT (lifecycle_kind = 'ephemeral' AND keep_alive)
    );

CREATE INDEX manager_conversation_sandboxes_pool_idx
    ON manager_conversation_sandboxes (workspace_id, created_at DESC, id DESC)
    WHERE pool_managed;

CREATE TABLE manager_sandbox_attachments (
    id uuid PRIMARY KEY,
    workspace_id uuid NOT NULL,
    sandbox_id uuid NOT NULL,
    session_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    access_mode text NOT NULL DEFAULT 'rw' CHECK (access_mode IN ('rw', 'ro')),
    isolation_mode text NOT NULL DEFAULT 'shared'
        CHECK (isolation_mode IN ('shared', 'git_worktree', 'dir_lock')),
    worktree_rel_path text NOT NULL DEFAULT '' CHECK (length(worktree_rel_path) <= 256),
    worktree_branch text NOT NULL DEFAULT '' CHECK (length(worktree_branch) <= 256),
    write_scopes text[] NOT NULL DEFAULT '{}'::text[],
    state text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'released')),
    created_at timestamp with time zone NOT NULL DEFAULT now(),
    released_at timestamp with time zone,
    FOREIGN KEY (workspace_id, sandbox_id)
        REFERENCES manager_conversation_sandboxes(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, session_id)
        REFERENCES manager_sessions(workspace_id, id) ON DELETE CASCADE,
    FOREIGN KEY (workspace_id, agent_id)
        REFERENCES platform_agents(workspace_id, id) ON DELETE CASCADE,
    CHECK (access_mode <> 'ro' OR (isolation_mode = 'shared' AND cardinality(write_scopes) = 0)),
    CHECK (isolation_mode <> 'git_worktree' OR (worktree_rel_path <> '' AND worktree_branch <> '')),
    CHECK (isolation_mode = 'git_worktree' OR (worktree_rel_path = '' AND worktree_branch = '')),
    CHECK (isolation_mode <> 'dir_lock' OR cardinality(write_scopes) > 0),
    CHECK ((state = 'released') = (released_at IS NOT NULL))
);

CREATE UNIQUE INDEX manager_sandbox_attachments_active_session_idx
    ON manager_sandbox_attachments (session_id)
    WHERE state = 'active';

CREATE INDEX manager_sandbox_attachments_sandbox_idx
    ON manager_sandbox_attachments (sandbox_id, state, created_at DESC);

-- +goose Down
DROP TABLE manager_sandbox_attachments;

DROP INDEX manager_conversation_sandboxes_pool_idx;

DELETE FROM manager_conversation_sandboxes WHERE pool_managed;

ALTER TABLE manager_conversation_sandboxes
    DROP CONSTRAINT manager_sandbox_ephemeral_keep_alive,
    DROP CONSTRAINT manager_sandbox_engine_pair,
    DROP CONSTRAINT manager_sandbox_engine_required,
    DROP CONSTRAINT manager_sandbox_owner,
    DROP CONSTRAINT manager_conversation_sandboxes_template_fkey,
    DROP COLUMN destroyed_at,
    DROP COLUMN created_by,
    DROP COLUMN lifecycle,
    DROP COLUMN idle_ttl_seconds,
    DROP COLUMN keep_alive,
    DROP COLUMN template_id,
    DROP COLUMN repo_kind,
    DROP COLUMN lifecycle_kind,
    DROP COLUMN name,
    DROP COLUMN pool_managed,
    ALTER COLUMN host_id SET NOT NULL,
    ALTER COLUMN manager_engine_id SET NOT NULL,
    DROP CONSTRAINT manager_conversation_sandboxes_workspace_id_id_key,
    ADD CONSTRAINT manager_sandbox_owner CHECK (
        (conversation_id IS NOT NULL AND task_id IS NULL AND session_id IS NULL)
        OR (conversation_id IS NULL AND (session_id IS NOT NULL OR task_id IS NOT NULL))
    );

DROP TABLE manager_sandbox_templates;
