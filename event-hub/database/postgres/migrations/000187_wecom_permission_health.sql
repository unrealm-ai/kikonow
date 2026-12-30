-- +goose Up
-- Platform owns operational permission health, separate from connection state.
CREATE TABLE platform_wecom_permission_health (
 binding_id uuid PRIMARY KEY REFERENCES platform_channel_bindings(id) ON DELETE CASCADE,
 connection_generation bigint NOT NULL,
 config_revision bigint NOT NULL,
 identity_epoch bigint NOT NULL,
 results jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(results) = 'object'),
 next_check_at timestamptz NOT NULL DEFAULT now(),
 lease_token uuid,
 lease_until timestamptz,
 CHECK ((lease_token IS NULL) = (lease_until IS NULL))
);
-- +goose Down
DROP TABLE platform_wecom_permission_health;
