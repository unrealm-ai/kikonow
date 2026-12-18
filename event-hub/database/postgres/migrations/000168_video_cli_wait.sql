-- +goose Up
ALTER TABLE platform_video_generations ADD COLUMN cli_wait boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE platform_video_generations DROP COLUMN cli_wait;
