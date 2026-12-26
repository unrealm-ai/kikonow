-- +goose Up
CREATE TABLE platform_legal_settings (
 singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
 version bigint NOT NULL DEFAULT 0 CHECK (version >= 0),
 enabled boolean NOT NULL DEFAULT false,
 require_consent_on_register boolean NOT NULL DEFAULT true,
 documents jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(documents) = 'array' AND jsonb_array_length(documents) <= 12),
 updated_by uuid REFERENCES platform_accounts(id) ON DELETE SET NULL,
 updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE platform_legal_settings;
