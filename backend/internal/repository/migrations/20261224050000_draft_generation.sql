-- +goose Up
-- Issue #1305: draft generation (low resolution Takes, promoted later). Off by default: generation stays one stage.
ALTER TABLE project ADD COLUMN draft_generation INTEGER NOT NULL DEFAULT 0 CHECK (draft_generation IN (0, 1));

-- +goose Down
ALTER TABLE project DROP COLUMN draft_generation;
