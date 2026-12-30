-- +goose Up
ALTER TABLE platform_feishu_permission_checks
    ADD COLUMN availability_next_check_at timestamptz NOT NULL DEFAULT now();

CREATE INDEX platform_feishu_availability_due
    ON platform_feishu_permission_checks(availability_next_check_at, binding_id)
    WHERE availability_status IN ('waiting_permission', 'applying');

-- +goose Down
DROP INDEX platform_feishu_availability_due;
ALTER TABLE platform_feishu_permission_checks DROP COLUMN availability_next_check_at;
