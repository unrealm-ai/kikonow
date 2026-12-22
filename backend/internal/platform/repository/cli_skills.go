package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

// Both paths compare immutable versions. A directly assigned Skill wins over
// a bundle. For two conflicting bundles, return both plugin versions.
const cliSkillConflicts = `
, pins AS (
    SELECT version_id, NULL::uuid AS plugin_version, touched FROM direct
    UNION ALL
    SELECT pin.version_id, v.id, p.touched
    FROM plugins p JOIN platform_plugin_versions v ON v.id=p.version_id
    CROSS JOIN LATERAL jsonb_to_recordset(v.cli_definition->'pins') pin(version_id uuid)
    WHERE v.workspace_id IS NULL AND v.execution_kind='cli'
), named AS (
    SELECT p.*, v.skill_id, v.technical_name
    FROM pins p JOIN platform_skill_versions v ON v.id=p.version_id
    WHERE v.workspace_id=$1 OR v.workspace_id IS NULL
)
SELECT DISTINCT a.plugin_version, a.technical_name
FROM named a JOIN named b ON a.skill_id=b.skill_id OR a.technical_name=b.technical_name
WHERE a.plugin_version IS NOT NULL AND a.version_id<>b.version_id AND (a.touched OR b.touched)
ORDER BY a.plugin_version, a.technical_name`

// Only reject conflicts involving this edit. A connection for a new version
// is checked in place of the old version, before the package upgrade.
func (m *modelTx) validateCLISkills(ctx context.Context, agent string, changed []string, candidate service.PackagePlugin) error {
	const bindings = `WITH packs AS (
    SELECT id, id=ANY($3::uuid[]) AS touched FROM platform_capability_packages
    WHERE workspace_id=$1 AND enabled AND (agent_id=NULLIF($2,'')::uuid OR (agent_id IS NULL AND id=ANY($3::uuid[])))
), direct AS (
    SELECT b.version_id, p.touched FROM packs p JOIN platform_capability_package_skills b ON p.id=b.package_id
), plugins AS (
    SELECT b.version_id, p.touched FROM packs p JOIN platform_capability_package_plugins b ON p.id=b.package_id
    WHERE b.plugin_id IS DISTINCT FROM NULLIF($4,'')::uuid
    UNION ALL SELECT NULLIF($5,'')::uuid, true WHERE $5<>''
)`
	var version, name string
	err := m.tx.QueryRowContext(ctx, bindings+cliSkillConflicts+" LIMIT 1", m.workspace, agent, changed, candidate.PluginID, candidate.VersionID).Scan(&version, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return service.Fail("cli_skill_conflict", 409, "CLI 配套技能与已有技能同名或版本不一致，请调整能力包中的技能 "+name)
}

func (t *packageTx) ConflictingCLIs(ctx context.Context, skills, plugins []string) ([]string, error) {
	const admitted = `WITH direct AS (SELECT unnest($2::uuid[]) AS version_id, true AS touched),
plugins AS (SELECT unnest($3::uuid[]) AS version_id, true AS touched)`
	rows, err := t.model.tx.QueryContext(ctx, admitted+cliSkillConflicts, t.model.workspace, skills, plugins)
	if err != nil {
		return nil, err
	}
	defer rows.Close() //nolint:errcheck // rows.Err reports iteration errors.
	var conflicts []string
	for rows.Next() {
		var version, name string
		if err := rows.Scan(&version, &name); err != nil {
			return nil, err
		}
		conflicts = append(conflicts, version)
	}
	return conflicts, rows.Err()
}
