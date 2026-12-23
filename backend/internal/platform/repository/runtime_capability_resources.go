package repository

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func (t *packageTx) loadSnapshotResources(ctx context.Context, packs []service.CapabilityPackage) error {
	if len(packs) == 0 {
		return nil
	}
	ids := make([]string, 0, len(packs))
	byID := make(map[string]*service.CapabilityPackage, len(packs))
	for i := range packs {
		p := &packs[i]
		ids = append(ids, p.ID)
		byID[p.ID] = p
		p.Skills = []service.PackageSkill{}
		p.Plugins = []service.PackagePlugin{}
	}
	// Read current bindings and validate their fixed versions together. Keep the
	// same resource locks and each package's own tool grants.
	rows, err := t.model.tx.QueryContext(ctx, `WITH skill_pins AS (
 SELECT b.package_id,b.skill_id AS resource_id,b.version_id,false AS plugin,NULL::jsonb AS tool_grants
 FROM platform_capability_package_skills b JOIN platform_skills s ON s.id=b.skill_id
 JOIN platform_skill_versions v ON v.id=b.version_id AND v.skill_id=s.id
 WHERE b.workspace_id=$1 AND b.package_id=ANY($2::uuid[]) AND (s.workspace_id=$1 OR s.workspace_id IS NULL)
 AND s.enabled AND s.archived_at IS NULL FOR SHARE OF s
), plugin_pins AS (
 SELECT b.package_id,b.plugin_id AS resource_id,b.version_id,true AS plugin,b.tool_grants
 FROM platform_capability_package_plugins b JOIN platform_plugins p ON p.id=b.plugin_id
 JOIN platform_plugin_versions v ON v.id=b.version_id AND v.plugin_id=p.id
 WHERE b.workspace_id=$1 AND b.package_id=ANY($2::uuid[]) AND (p.workspace_id=$1 OR p.workspace_id IS NULL)
 AND p.enabled AND p.archived_at IS NULL AND v.distribution='manual' FOR SHARE OF p
)
 SELECT * FROM skill_pins UNION ALL SELECT * FROM plugin_pins ORDER BY package_id,plugin,resource_id`, t.model.workspace, ids)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Rows are explicitly closed before connection registration.
	for rows.Next() {
		var pack, resource, version string
		var plugin bool
		var grants []byte
		if err = rows.Scan(&pack, &resource, &version, &plugin, &grants); err != nil {
			return err
		}
		p := byID[pack]
		if !plugin {
			p.Skills = append(p.Skills, service.PackageSkill{SkillID: resource, VersionID: version})
			continue
		}
		pin := service.PackagePlugin{PluginID: resource, VersionID: version}
		if len(grants) > 0 {
			if err = json.Unmarshal(grants, &pin.ToolGrants); err != nil {
				return err
			}
		}
		p.Plugins = append(p.Plugins, pin)
	}
	if err = errors.Join(rows.Err(), rows.Close()); err != nil {
		return err
	}
	registered := make(map[[3]string]bool)
	for _, p := range packs {
		for _, pin := range p.Plugins {
			key := [3]string{p.AgentID, pin.PluginID, pin.VersionID}
			if registered[key] {
				continue
			}
			if err = ensureExecutionConnection(ctx, t.model.tx, t.model.workspace, p.AgentID, pin); err != nil {
				return err
			}
			registered[key] = true
		}
	}
	return nil
}
