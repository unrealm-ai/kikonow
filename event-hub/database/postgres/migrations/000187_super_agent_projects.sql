-- +goose Up
-- Platform owns workspace Projects (permissions, assigned AI Employees, and Plugins).
-- Manager references Projects from Task Cards and Project-scoped TaskSpaces.
-- Event Hub executes this schema migration only.

CREATE TABLE platform_projects (
    id uuid NOT NULL,
    workspace_id uuid NOT NULL,
    name text NOT NULL,
    description text DEFAULT ''::text NOT NULL,
    status text DEFAULT 'active'::text NOT NULL,
    permissions jsonb DEFAULT '{"member_access":{"mode":"workspace","allow_user_ids":[],"deny_user_ids":[],"allow_channel_principals":true},"tool_policy":{"mode":"allow_all","allowed_tools":[],"denied_tools":[],"require_explicit_authorization":false},"enforce_authorization_whitelist":false,"allowed_authorization_ids":[],"execution_policy":{"allow_handoff_within_project":true,"require_human_confirmation_for_writes":false}}'::jsonb NOT NULL,
    version bigint DEFAULT 1 NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT platform_projects_pkey PRIMARY KEY (id),
    CONSTRAINT platform_projects_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT platform_projects_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES platform_workspaces(id) ON DELETE CASCADE,
    CONSTRAINT platform_projects_created_by_fkey FOREIGN KEY (created_by) REFERENCES platform_accounts(id),
    CONSTRAINT platform_projects_name_check CHECK ((char_length(btrim(name)) >= 1) AND (char_length(name) <= 120)),
    CONSTRAINT platform_projects_description_check CHECK (char_length(description) <= 2000),
    CONSTRAINT platform_projects_status_check CHECK (status = ANY (ARRAY['active'::text, 'archived'::text])),
    CONSTRAINT platform_projects_permissions_check CHECK (jsonb_typeof(permissions) = 'object'::text),
    CONSTRAINT platform_projects_version_check CHECK (version > 0)
);

CREATE INDEX platform_projects_workspace_list_idx
    ON platform_projects (workspace_id, status, created_at DESC, id DESC);

CREATE TABLE platform_project_agents (
    workspace_id uuid NOT NULL,
    project_id uuid NOT NULL,
    agent_id uuid NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT platform_project_agents_pkey PRIMARY KEY (project_id, agent_id),
    CONSTRAINT platform_project_agents_project_fkey FOREIGN KEY (workspace_id, project_id)
        REFERENCES platform_projects(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT platform_project_agents_agent_fkey FOREIGN KEY (workspace_id, agent_id)
        REFERENCES platform_agents(workspace_id, id) ON DELETE CASCADE
);

CREATE INDEX platform_project_agents_workspace_agent_idx
    ON platform_project_agents (workspace_id, agent_id, enabled);

CREATE TABLE platform_project_plugins (
    workspace_id uuid NOT NULL,
    project_id uuid NOT NULL,
    plugin_id uuid NOT NULL,
    version_id uuid NOT NULL,
    authorization_id uuid,
    tool_grants jsonb,
    enabled boolean DEFAULT true NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT platform_project_plugins_pkey PRIMARY KEY (project_id, plugin_id),
    CONSTRAINT platform_project_plugins_project_fkey FOREIGN KEY (workspace_id, project_id)
        REFERENCES platform_projects(workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT platform_project_plugins_plugin_fkey FOREIGN KEY (plugin_id)
        REFERENCES platform_plugins(id) ON DELETE RESTRICT,
    CONSTRAINT platform_project_plugins_version_fkey FOREIGN KEY (plugin_id, version_id)
        REFERENCES platform_plugin_versions(plugin_id, id) ON DELETE RESTRICT,
    CONSTRAINT platform_project_plugins_authorization_fkey FOREIGN KEY (workspace_id, plugin_id, authorization_id)
        REFERENCES platform_plugin_authorizations(workspace_id, plugin_id, id) ON DELETE SET NULL (authorization_id),
    CONSTRAINT platform_project_plugins_tool_grants_check CHECK (tool_grants IS NULL OR jsonb_typeof(tool_grants) = 'array'::text)
);

CREATE INDEX platform_project_plugins_workspace_plugin_idx
    ON platform_project_plugins (workspace_id, plugin_id, enabled);

CREATE INDEX platform_project_plugins_authorization_idx
    ON platform_project_plugins (workspace_id, authorization_id)
    WHERE authorization_id IS NOT NULL;

ALTER TABLE manager_tasks
    ADD COLUMN project_id uuid;

ALTER TABLE manager_tasks
    ADD CONSTRAINT manager_tasks_project_fkey
    FOREIGN KEY (workspace_id, project_id)
    REFERENCES platform_projects(workspace_id, id)
    ON DELETE RESTRICT;

CREATE INDEX manager_tasks_workspace_project_created_idx
    ON manager_tasks (workspace_id, project_id, created_at DESC, id DESC)
    WHERE project_id IS NOT NULL;

ALTER TABLE manager_task_spaces
    ADD COLUMN project_id uuid;

ALTER TABLE manager_task_spaces
    ADD CONSTRAINT manager_task_spaces_project_fkey
    FOREIGN KEY (workspace_id, project_id)
    REFERENCES platform_projects(workspace_id, id)
    ON DELETE RESTRICT;

ALTER TABLE manager_task_spaces
    ADD CONSTRAINT manager_task_spaces_project_debug_exclusive
    CHECK (project_id IS NULL OR debug_package_ids IS NULL);

CREATE INDEX manager_task_spaces_project_idx
    ON manager_task_spaces (workspace_id, project_id)
    WHERE project_id IS NOT NULL;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_project_member_allowed(ws uuid, project uuid, actor uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT EXISTS(
   SELECT 1
   FROM platform_projects pj
   JOIN platform_members m ON m.workspace_id = pj.workspace_id AND m.user_id = actor AND m.status = 'active'
   WHERE pj.workspace_id = ws AND pj.id = project AND pj.status = 'active'
   AND (
     m.role IN ('owner', 'admin')
     OR CASE COALESCE(pj.permissions->'member_access'->>'mode', 'workspace')
       WHEN 'allowlist' THEN
         (COALESCE(pj.permissions->'member_access'->'allow_user_ids', '[]'::jsonb) ? actor::text)
         AND NOT (COALESCE(pj.permissions->'member_access'->'deny_user_ids', '[]'::jsonb) ? actor::text)
       WHEN 'denylist' THEN
         NOT (COALESCE(pj.permissions->'member_access'->'deny_user_ids', '[]'::jsonb) ? actor::text)
       ELSE true
     END
   )
 );
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION platform_project_member_readable(ws uuid, project uuid, actor uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT EXISTS(
   SELECT 1
   FROM platform_projects pj
   JOIN platform_members m ON m.workspace_id = pj.workspace_id AND m.user_id = actor AND m.status = 'active'
   WHERE pj.workspace_id = ws AND pj.id = project AND pj.status IN ('active', 'archived')
   AND (
     m.role IN ('owner', 'admin')
     OR CASE COALESCE(pj.permissions->'member_access'->>'mode', 'workspace')
       WHEN 'allowlist' THEN
         (COALESCE(pj.permissions->'member_access'->'allow_user_ids', '[]'::jsonb) ? actor::text)
         AND NOT (COALESCE(pj.permissions->'member_access'->'deny_user_ids', '[]'::jsonb) ? actor::text)
       WHEN 'denylist' THEN
         NOT (COALESCE(pj.permissions->'member_access'->'deny_user_ids', '[]'::jsonb) ? actor::text)
       ELSE true
     END
   )
 );
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_task_space_actor_allowed(space uuid, actor text, employee uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT EXISTS(SELECT 1 FROM manager_task_spaces p JOIN manager_task_space_agents g ON g.task_space_id=p.id
 JOIN platform_members m ON m.workspace_id=p.workspace_id AND m.user_id::text=actor AND m.status='active'
 JOIN platform_agents a ON a.id=g.agent_id AND a.workspace_id=p.workspace_id
 WHERE p.id=space AND p.lifecycle='active' AND g.agent_id=employee AND g.status='active'
 AND CASE
   WHEN p.project_id IS NOT NULL THEN
     a.enabled
     AND p.created_by::text = actor
     AND platform_project_member_allowed(p.workspace_id, p.project_id, m.user_id)
     AND EXISTS(SELECT 1 FROM platform_project_agents pa WHERE pa.workspace_id = p.workspace_id AND pa.project_id = p.project_id AND pa.agent_id = employee AND pa.enabled)
   WHEN p.debug_package_ids IS NULL THEN
     p.created_by::text=actor AND platform_agent_web_allowed(p.workspace_id,employee,m.user_id)
   ELSE
     a.enabled AND platform_can_manage_agent(p.workspace_id,employee,m.user_id)
 END);
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION manager_task_space_actor_allowed(space uuid, actor text, employee uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
 SELECT EXISTS(SELECT 1 FROM manager_task_spaces p JOIN manager_task_space_agents g ON g.task_space_id=p.id
 JOIN platform_members m ON m.workspace_id=p.workspace_id AND m.user_id::text=actor AND m.status='active'
 JOIN platform_agents a ON a.id=g.agent_id AND a.workspace_id=p.workspace_id
 WHERE p.id=space AND p.lifecycle='active' AND g.agent_id=employee AND g.status='active'
 AND CASE WHEN p.debug_package_ids IS NULL
   THEN p.created_by::text=actor AND platform_agent_web_allowed(p.workspace_id,employee,m.user_id)
   ELSE a.enabled AND platform_can_manage_agent(p.workspace_id,employee,m.user_id)
 END);
$$;
-- +goose StatementEnd

DROP FUNCTION platform_project_member_readable(uuid, uuid, uuid);
DROP FUNCTION platform_project_member_allowed(uuid, uuid, uuid);

DROP INDEX manager_task_spaces_project_idx;
ALTER TABLE manager_task_spaces
    DROP CONSTRAINT manager_task_spaces_project_debug_exclusive,
    DROP CONSTRAINT manager_task_spaces_project_fkey,
    DROP COLUMN project_id;

DROP INDEX manager_tasks_workspace_project_created_idx;
ALTER TABLE manager_tasks
    DROP CONSTRAINT manager_tasks_project_fkey,
    DROP COLUMN project_id;

DROP TABLE platform_project_plugins;
DROP TABLE platform_project_agents;
DROP TABLE platform_projects;
