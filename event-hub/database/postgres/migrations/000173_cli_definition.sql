-- +goose Up
-- Immutable official CLI metadata, never credential values.
ALTER TABLE platform_plugin_versions ADD COLUMN cli_definition jsonb
 CHECK (cli_definition IS NULL OR (execution_kind='cli' AND jsonb_typeof(cli_definition)='object'));

-- Revision 23 shipped only these three versions. Preserve their original Skill
-- pins and wire formats without copying credentials or upgrading any package.
UPDATE platform_plugin_versions v SET cli_definition = old.definition
FROM (VALUES
 ('74e832ac-70a0-844d-8256-327ccacea100'::uuid, '{"commands":["ffmpeg","ffprobe"],"version":"debian-trixie","auth":{"type":"none"},"skills":["ffmpeg-media"],"pins":[{"skill_id":"67d9f619-0764-8a80-a26c-fa8668edfd5f","version_id":"fb1989b1-e562-8241-b320-d35728006123"}]}'::jsonb),
 ('103ba444-0fad-8fef-bceb-1bb4829c04bd'::uuid, '{"commands":["gh"],"version":"2.102.0","auth":{"type":"token","provider":"github_pat","fields":[{"key":"token","zh":"GitHub 个人访问令牌","en":"GitHub personal access token","secret":true}]},"env":{"GH_TOKEN":{"from":"token","secret":true}},"config_dir":"GH_CONFIG_DIR","defaults":{"GH_NO_UPDATE_NOTIFIER":"1","GH_PROMPT_DISABLED":"1"},"skills":["github-files"],"pins":[{"skill_id":"978b0472-b81a-8469-a593-67bc2c7a68c3","version_id":"28d3be8e-2dcd-8ab7-996b-c506bc9094df"}]}'::jsonb),
 ('a4147d41-6d19-8e13-8820-b45a930b3371'::uuid, '{"commands":["lark-cli"],"version":"1.0.101","auth":{"type":"custom","provider":"feishu_app","fields":[{"key":"app_id","zh":"飞书 App ID","en":"Feishu App ID","secret":false},{"key":"app_secret","zh":"飞书 App Secret","en":"Feishu App Secret","secret":true}]},"env":{"LARKSUITE_CLI_APP_ID":{"from":"app_id"},"LARKSUITE_CLI_TENANT_ACCESS_TOKEN":{"issued":"access_token","secret":true},"LARKSUITE_CLI_BRAND":{"value":"feishu"},"LARKSUITE_CLI_STRICT_MODE":{"value":"bot"},"LARKSUITE_CLI_DEFAULT_AS":{"value":"bot"}},"config_dir":"LARKSUITE_CLI_CONFIG_DIR","skills":["feishu-bot"],"pins":[{"skill_id":"31f90c9a-5e29-88d0-923b-399ec768cb9c","version_id":"730a9fd9-47be-80e3-9f26-5848d6d0b843"}]}'::jsonb)
) AS old(id, definition)
WHERE v.id=old.id AND v.execution_kind='cli' AND v.workspace_id IS NULL;

-- +goose Down
ALTER TABLE platform_plugin_versions DROP COLUMN cli_definition;
