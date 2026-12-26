-- +goose Up
-- Platform owns WeChat website QR login configuration, attempts, and account bindings.
-- Event Hub executes this schema migration only.

ALTER TABLE platform_oauth_app_configs
 DROP CONSTRAINT platform_oauth_app_configs_check,
 ADD CONSTRAINT platform_oauth_app_configs_check CHECK (
  (provider = 'github' AND purpose = 'plugin') OR
  (provider = 'wechat' AND purpose = 'auth')
 );

ALTER TABLE platform_accounts
 ALTER COLUMN email DROP NOT NULL,
 ADD CONSTRAINT platform_accounts_email_nonempty_check CHECK (
  email IS NULL OR email <> ''
 ),
 ADD CONSTRAINT platform_accounts_verified_requires_email CHECK (
  NOT email_verified OR email IS NOT NULL
 ),
 DROP CONSTRAINT platform_mcp_identity,
 ADD CONSTRAINT platform_mcp_identity CHECK (
  mcp_workspace_id IS NULL OR (
   email IS NOT NULL AND email = ('mcp:' || id::text)
   AND password_hash IS NULL AND NOT email_verified AND NOT is_platform_admin
  )
 );

ALTER TABLE platform_email_challenges
 DROP CONSTRAINT platform_email_challenges_purpose_check,
 ADD CONSTRAINT platform_email_challenges_purpose_check CHECK (
  purpose IN ('register', 'login', 'reset_password', 'verify_login', 'bind_email')
 );

CREATE TABLE platform_account_wechat_identities (
 account_id uuid PRIMARY KEY REFERENCES platform_accounts(id) ON DELETE CASCADE,
 app_id text NOT NULL CHECK (app_id <> '' AND length(app_id) <= 256),
 openid text NOT NULL CHECK (openid <> '' AND length(openid) <= 256),
 unionid text NOT NULL DEFAULT '' CHECK (length(unionid) <= 256),
 nickname text NOT NULL DEFAULT '' CHECK (length(nickname) <= 200),
 avatar_url text NOT NULL DEFAULT '' CHECK (length(avatar_url) <= 2048),
 bound_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE (app_id, openid)
);

CREATE UNIQUE INDEX platform_account_wechat_identities_unionid_idx
 ON platform_account_wechat_identities (unionid) WHERE unionid <> '';

CREATE TABLE platform_wechat_auth_attempts (
 id uuid PRIMARY KEY,
 purpose text NOT NULL CHECK (purpose IN ('login', 'bind')),
 state_hash text NOT NULL UNIQUE CHECK (state_hash ~ '^[0-9a-f]{64}$'),
 client_secret_hash text NOT NULL CHECK (client_secret_hash ~ '^[0-9a-f]{64}$'),
 actor_id uuid REFERENCES platform_accounts(id) ON DELETE CASCADE,
 session_hash text NOT NULL DEFAULT '',
 referral_code text NOT NULL DEFAULT '',
 app_id text NOT NULL CHECK (app_id <> '' AND length(app_id) <= 256),
 app_pin text NOT NULL CHECK (app_pin ~ '^[0-9a-f]{64}$'),
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'verified', 'completed', 'failed')),
 wechat_openid text NOT NULL DEFAULT '' CHECK (length(wechat_openid) <= 256),
 wechat_unionid text NOT NULL DEFAULT '' CHECK (length(wechat_unionid) <= 256),
 wechat_nickname text NOT NULL DEFAULT '' CHECK (length(wechat_nickname) <= 200),
 wechat_avatar_url text NOT NULL DEFAULT '' CHECK (length(wechat_avatar_url) <= 2048),
 error_code text NOT NULL DEFAULT '' CHECK (length(error_code) <= 128),
 error_message text NOT NULL DEFAULT '' CHECK (length(error_message) <= 500),
 expires_at timestamptz NOT NULL,
 verified_at timestamptz,
 completed_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT now(),
 CHECK ((purpose = 'bind') = (actor_id IS NOT NULL)),
 CHECK (purpose <> 'bind' OR session_hash <> ''),
 CHECK (purpose <> 'bind' OR referral_code = '')
);

CREATE INDEX platform_wechat_auth_attempts_expires_idx
 ON platform_wechat_auth_attempts (expires_at);

-- +goose Down
DROP TABLE platform_wechat_auth_attempts;
DROP TABLE platform_account_wechat_identities;

ALTER TABLE platform_email_challenges
 DROP CONSTRAINT platform_email_challenges_purpose_check,
 ADD CONSTRAINT platform_email_challenges_purpose_check CHECK (
  purpose IN ('register', 'login', 'reset_password', 'verify_login')
 );

ALTER TABLE platform_accounts
 DROP CONSTRAINT platform_mcp_identity,
 ADD CONSTRAINT platform_mcp_identity CHECK (
  mcp_workspace_id IS NULL OR (
   email = ('mcp:' || id::text)
   AND password_hash IS NULL AND NOT email_verified AND NOT is_platform_admin
  )
 ),
 DROP CONSTRAINT platform_accounts_verified_requires_email,
 DROP CONSTRAINT platform_accounts_email_nonempty_check,
 ALTER COLUMN email SET NOT NULL;

DELETE FROM platform_oauth_app_configs WHERE provider = 'wechat' AND purpose = 'auth';

ALTER TABLE platform_oauth_app_configs
 DROP CONSTRAINT platform_oauth_app_configs_check,
 ADD CONSTRAINT platform_oauth_app_configs_check CHECK (
  provider = 'github' AND purpose = 'plugin'
 );
