-- +goose Up
CREATE TABLE platform_mcp_network_settings (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    version bigint NOT NULL DEFAULT 1 CHECK (version > 0),
    private_cidrs text NOT NULL,
    updated_by uuid REFERENCES platform_accounts(id) ON DELETE SET NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE platform_mcp_network_settings;
