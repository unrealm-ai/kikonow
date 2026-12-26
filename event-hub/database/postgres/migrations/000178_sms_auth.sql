-- +goose Up
-- Platform owns these records; Event Hub owns only schema migration execution.

ALTER TABLE platform_accounts
    ADD COLUMN phone text,
    ADD COLUMN phone_verified boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT platform_accounts_phone_key UNIQUE (phone),
    ADD CONSTRAINT platform_accounts_phone_check CHECK (phone IS NULL OR phone ~ '^\+861[3-9][0-9]{9}$'),
    ADD CONSTRAINT platform_accounts_phone_verified_check CHECK (NOT phone_verified OR phone IS NOT NULL),
    ADD CONSTRAINT platform_mcp_no_phone CHECK (mcp_workspace_id IS NULL OR (phone IS NULL AND NOT phone_verified));

CREATE TABLE platform_sms_settings (
    singleton boolean PRIMARY KEY CHECK (singleton),
    version bigint NOT NULL CHECK (version > 0),
    enabled boolean NOT NULL,
    provider text NOT NULL CHECK (provider IN ('', 'aliyun', 'tencent')),
    sign_name text NOT NULL,
    template_code text NOT NULL,
    region text NOT NULL DEFAULT '',
    sdk_app_id text NOT NULL DEFAULT '',
    access_key_id text NOT NULL,
    access_key_secret_ciphertext bytea,
    template_include_ttl boolean NOT NULL DEFAULT false,
    updated_by uuid NOT NULL REFERENCES platform_accounts(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT platform_sms_settings_enabled_provider_check CHECK (NOT enabled OR provider IN ('aliyun', 'tencent'))
);

CREATE TABLE platform_sms_challenges (
    id uuid PRIMARY KEY,
    phone text NOT NULL CHECK (phone ~ '^\+861[3-9][0-9]{9}$'),
    purpose text NOT NULL CHECK (purpose IN ('auth')),
    code_hash text NOT NULL,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz,
    send_retry_at timestamptz
);

CREATE INDEX platform_sms_challenges_phone_purpose ON platform_sms_challenges(phone, purpose, created_at DESC);

-- +goose Down
DROP TABLE platform_sms_challenges;
DROP TABLE platform_sms_settings;

ALTER TABLE platform_accounts
    DROP CONSTRAINT platform_mcp_no_phone,
    DROP CONSTRAINT platform_accounts_phone_verified_check,
    DROP CONSTRAINT platform_accounts_phone_check,
    DROP CONSTRAINT platform_accounts_phone_key,
    DROP COLUMN phone_verified,
    DROP COLUMN phone;
