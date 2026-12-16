-- +goose Up
ALTER TABLE platform_plugin_oauth_attempts
    ADD COLUMN redirect_uri text NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE platform_plugin_oauth_attempts
    DROP COLUMN redirect_uri;
