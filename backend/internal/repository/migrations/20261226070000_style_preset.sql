-- +goose Up
-- Issue #1332: the Style Preset of a Project. '' is unspecified (edit as before presets); new Projects are 'auto'.
ALTER TABLE project ADD COLUMN style_preset TEXT NOT NULL DEFAULT '' CHECK (style_preset IN ('', 'auto', 'clean', 'luxury', 'pop', 'minimal'));

-- +goose Down
ALTER TABLE project DROP COLUMN style_preset;
