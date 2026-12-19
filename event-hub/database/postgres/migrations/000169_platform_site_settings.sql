-- +goose Up
CREATE TABLE platform_site_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 version bigint NOT NULL DEFAULT 0 CHECK (version >= 0),
 wechat_group_qr text NOT NULL DEFAULT '',
 contact_emails jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(contact_emails) = 'array' AND jsonb_array_length(contact_emails) <= 3),
 contact_phone text NOT NULL DEFAULT '',
 icp_filing text NOT NULL DEFAULT '',
 public_security_filing text NOT NULL DEFAULT '',
 company_name text NOT NULL DEFAULT '',
 company_website text NOT NULL DEFAULT '',
 updated_by uuid REFERENCES platform_accounts(id) ON DELETE SET NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE platform_site_settings;
