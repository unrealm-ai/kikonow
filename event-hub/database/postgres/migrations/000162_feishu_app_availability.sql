-- +goose Up
ALTER TABLE platform_feishu_permission_checks
    ADD COLUMN availability_status text NOT NULL DEFAULT ''
        CHECK (availability_status IN ('', 'waiting_permission', 'applying', 'applied', 'failed', 'uncertain')),
    ADD COLUMN availability_requested_by uuid;

-- +goose Down
ALTER TABLE platform_feishu_permission_checks
    DROP COLUMN availability_requested_by,
    DROP COLUMN availability_status;
