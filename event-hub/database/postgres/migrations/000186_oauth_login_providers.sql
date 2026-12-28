-- +goose Up
-- Platform owns Google and GitHub website OAuth login configurations, attempts, and account bindings.
-- Event Hub executes this schema migration only.

ALTER TABLE platform_oauth_app_configs
 DROP CONSTRAINT platform_oauth_app_configs_check,
 ADD CONSTRAINT platform_oauth_app_configs_check CHECK (
  (provider = 'github' AND purpose = 'plugin') OR
  (provider = 'wechat' AND purpose = 'auth') OR
  (provider = 'google' AND purpose = 'auth') OR
  (provider = 'github' AND purpose = 'auth')
 );

CREATE TABLE platform_account_oauth_identities (
 account_id uuid NOT NULL REFERENCES platform_accounts(id) ON DELETE CASCADE,
 provider text NOT NULL CHECK (provider IN ('google', 'github')),
 provider_user_id text NOT NULL CHECK (provider_user_id <> '' AND length(provider_user_id) <= 256),
 email text NOT NULL DEFAULT '' CHECK (email = lower(email) AND length(email) <= 254),
 email_verified boolean NOT NULL DEFAULT false,
 login text NOT NULL DEFAULT '' CHECK (length(login) <= 200),
 display_name text NOT NULL DEFAULT '' CHECK (length(display_name) <= 200),
 avatar_url text NOT NULL DEFAULT '' CHECK (length(avatar_url) <= 2048),
 bound_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY (account_id, provider),
 UNIQUE (provider, provider_user_id)
);

CREATE TABLE platform_oauth_auth_attempts (
 id uuid PRIMARY KEY,
 provider text NOT NULL CHECK (provider IN ('google', 'github')),
 purpose text NOT NULL CHECK (purpose IN ('login', 'bind')),
 state_hash text NOT NULL UNIQUE CHECK (state_hash ~ '^[0-9a-f]{64}$'),
 client_secret_hash text NOT NULL CHECK (client_secret_hash ~ '^[0-9a-f]{64}$'),
 pkce_verifier text NOT NULL DEFAULT '' CHECK (length(pkce_verifier) <= 256),
 actor_id uuid REFERENCES platform_accounts(id) ON DELETE CASCADE,
 session_hash text NOT NULL DEFAULT '',
 referral_code text NOT NULL DEFAULT '' CHECK (length(referral_code) <= 128),
 client_id text NOT NULL CHECK (client_id <> '' AND length(client_id) <= 256),
 app_pin text NOT NULL CHECK (app_pin ~ '^[0-9a-f]{64}$'),
 status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'verified', 'completed', 'failed')),
 provider_user_id text NOT NULL DEFAULT '' CHECK (length(provider_user_id) <= 256),
 email text NOT NULL DEFAULT '' CHECK (email = lower(email) AND length(email) <= 254),
 email_verified boolean NOT NULL DEFAULT false,
 login text NOT NULL DEFAULT '' CHECK (length(login) <= 200),
 display_name text NOT NULL DEFAULT '' CHECK (length(display_name) <= 200),
 avatar_url text NOT NULL DEFAULT '' CHECK (length(avatar_url) <= 2048),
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

CREATE INDEX platform_oauth_auth_attempts_expires_idx
 ON platform_oauth_auth_attempts (expires_at);

-- +goose Down
DROP TABLE platform_oauth_auth_attempts;
DROP TABLE platform_account_oauth_identities;

DELETE FROM platform_oauth_app_configs WHERE provider IN ('google', 'github') AND purpose = 'auth';

ALTER TABLE platform_oauth_app_configs
 DROP CONSTRAINT platform_oauth_app_configs_check,
 ADD CONSTRAINT platform_oauth_app_configs_check CHECK (
  (provider = 'github' AND purpose = 'plugin') OR
  (provider = 'wechat' AND purpose = 'auth')
 );
