-- +goose Up
ALTER TABLE platform_model_profiles
 ADD COLUMN context_window integer
 CHECK (context_window IS NULL OR (context_window > 0 AND context_window <= 10000000));

ALTER TABLE platform_model_profile_versions
 ADD COLUMN context_window integer
 CHECK (context_window IS NULL OR (context_window > 0 AND context_window <= 10000000));

ALTER TABLE platform_proxy_models
 ADD COLUMN context_window integer
 CHECK (context_window IS NULL OR (context_window > 0 AND context_window <= 10000000));

-- +goose Down
ALTER TABLE platform_proxy_models DROP COLUMN IF EXISTS context_window;
ALTER TABLE platform_model_profile_versions DROP COLUMN IF EXISTS context_window;
ALTER TABLE platform_model_profiles DROP COLUMN IF EXISTS context_window;
