-- +goose Up
-- Issue #1302 (spec/spec.md §16.1, spec/architecture/er.md): the plan variants. A variant_set is one proposal for a source Project, a
-- variant one differently angled Concept / Script of it (content: domain.ScriptDoc). A variant chosen for generation gets a Project of its
-- own (child_project_id); confirmed_at is when its generation was allowed to start.
CREATE TABLE variant_set (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
);
CREATE INDEX idx_variant_set_project ON variant_set (project_id);

CREATE TABLE variant (
    id               TEXT PRIMARY KEY,
    set_id           TEXT NOT NULL REFERENCES variant_set (id) ON DELETE CASCADE,
    position         INTEGER NOT NULL CHECK (position >= 0),
    angle            TEXT NOT NULL,
    hook             TEXT NOT NULL,
    intent           TEXT NOT NULL DEFAULT '',
    content          TEXT NOT NULL CHECK (json_valid(content)),
    child_project_id TEXT UNIQUE REFERENCES project (id) ON DELETE SET NULL,
    confirmed_at     TEXT,
    auto_export      INTEGER NOT NULL DEFAULT 0 CHECK (auto_export IN (0, 1)),
    export_error     TEXT NOT NULL DEFAULT '',
    UNIQUE (set_id, position)
);

-- +goose Down
DROP TABLE variant;
DROP TABLE variant_set;
