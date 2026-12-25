-- +goose Up
-- Issue #1308 (spec/spec.md §10.2): what a Reference Pack does with the supplied photo of the product.
ALTER TABLE project ADD COLUMN supplied_photo_mode TEXT NOT NULL DEFAULT 'strict' CHECK (supplied_photo_mode IN ('strict', 'arrange'));

-- +goose Down
ALTER TABLE project DROP COLUMN supplied_photo_mode;
