-- +goose Up
-- The CLI executes natively with an employee PAT. A legacy MCP authorization
-- is not transferable: it may be OAuth, shared, or restricted to specific tools.
UPDATE platform_plugins
SET enabled=false, listed=false, version=version+1, updated_at=now()
WHERE workspace_id IS NULL AND builtin_key IN ('github','github_pat')
  AND (enabled OR listed);

-- +goose Down
-- Do not silently reactivate retired credentials or change old task snapshots.
SELECT 1;
