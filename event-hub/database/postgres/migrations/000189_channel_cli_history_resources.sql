-- +goose Up
CREATE TABLE manager_channel_cli_history_resources (
 input_id uuid NOT NULL REFERENCES manager_inputs(id) ON DELETE CASCADE,
 provider text NOT NULL CHECK(provider IN ('feishu','wecom')),
 binding_id uuid NOT NULL REFERENCES platform_channel_bindings(id) ON DELETE CASCADE,
 source_kind text NOT NULL CHECK(source_kind IN ('history','office')),
 source_ref text NOT NULL,
 grant_id uuid REFERENCES manager_group_history_grants(id) ON DELETE CASCADE,
 resource_id_hash text NOT NULL CHECK(resource_id_hash ~ '^[a-f0-9]{64}$'),
 CHECK(source_kind='history' OR (provider='wecom' AND grant_id IS NULL)),
 PRIMARY KEY(input_id,provider,binding_id,source_kind,source_ref,resource_id_hash)
);
CREATE INDEX manager_channel_cli_history_resource_lookup ON manager_channel_cli_history_resources(input_id,provider,binding_id,resource_id_hash);
-- +goose StatementBegin
CREATE FUNCTION manager_channel_cli_history_cleanup() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 DELETE FROM manager_channel_cli_history_resources WHERE input_id=NEW.id;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER manager_channel_cli_history_cleanup_input AFTER UPDATE OF status ON manager_inputs
 FOR EACH ROW WHEN (OLD.status='started' AND NEW.status<>'started') EXECUTE FUNCTION manager_channel_cli_history_cleanup();
-- +goose StatementBegin
CREATE FUNCTION manager_channel_cli_history_record_read(grant_id uuid,source_input uuid) RETURNS boolean LANGUAGE plpgsql AS $$
 DECLARE g manager_group_history_grants%ROWTYPE;
 BEGIN
 SELECT * INTO g FROM manager_group_history_grants WHERE id=grant_id AND input_id=source_input;
 IF NOT FOUND THEN RETURN false; END IF;
 PERFORM pg_advisory_xact_lock(hashtextextended('sharing-lineage:'||g.workspace_id::text,0));
 IF NOT manager_shared_history_grant_allowed(g.id) OR
 (manager_sharing_scope_key(g.source_ref)<>manager_sharing_scope_key(g.target_ref) AND EXISTS (
 SELECT 1 FROM manager_group_sharing_lineage l WHERE l.workspace_id=g.workspace_id AND l.destination_key=manager_sharing_scope_key(g.source_ref)
 AND l.source_key<>manager_sharing_scope_key(g.target_ref) AND NOT EXISTS (
 SELECT 1 FROM manager_group_history_grants ancestor WHERE ancestor.input_id=g.input_id AND manager_sharing_scope_key(ancestor.source_ref)=l.source_key
 AND manager_sharing_scope_key(ancestor.target_ref)=manager_sharing_scope_key(g.target_ref) AND manager_shared_history_grant_allowed(ancestor.id)
 ))) THEN RETURN false; END IF;
 INSERT INTO manager_group_sharing_lineage(workspace_id,destination_key,source_key,source_ref)
 VALUES(g.workspace_id,manager_sharing_scope_key(g.target_ref),manager_sharing_scope_key(g.source_ref),g.source_ref) ON CONFLICT DO NOTHING;
 INSERT INTO manager_group_sharing_lineage(workspace_id,destination_key,source_key,source_ref)
 SELECT g.workspace_id,manager_sharing_scope_key(g.target_ref),l.source_key,l.source_ref FROM manager_group_sharing_lineage l
 WHERE l.workspace_id=g.workspace_id AND l.destination_key=manager_sharing_scope_key(g.source_ref) ON CONFLICT DO NOTHING;
 RETURN true;
 END;
$$;
-- +goose StatementEnd
-- +goose Down
DROP FUNCTION manager_channel_cli_history_record_read(uuid,uuid);
DROP TRIGGER manager_channel_cli_history_cleanup_input ON manager_inputs;
DROP FUNCTION manager_channel_cli_history_cleanup();
DROP TABLE manager_channel_cli_history_resources;
