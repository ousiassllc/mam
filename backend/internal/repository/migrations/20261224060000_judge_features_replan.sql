-- +goose Up
-- Issue #1306 (spec/spec.md §12.6, §12.7, §13.1): the optional abilities of the Judge per Project (all off without a row) and the
-- proposals to bring the following Shots in line with an adopted Take. edits is the JSON of []replan.Edit; status 'none' records a
-- Take that was looked at and needs no change. The Approval card of a proposal is chat_message.ref_type = 'replan_proposal'.
CREATE TABLE project_judge_feature (
    project_id    TEXT PRIMARY KEY REFERENCES project (id) ON DELETE CASCADE,
    audio_judge   INTEGER NOT NULL DEFAULT 0,
    replan        INTEGER NOT NULL DEFAULT 0,
    repair_memory INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE replan_proposal (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL REFERENCES project (id) ON DELETE CASCADE,
    shot_id     TEXT NOT NULL REFERENCES shot (id) ON DELETE CASCADE,
    take_id     TEXT NOT NULL REFERENCES take (id) ON DELETE CASCADE,
    status      TEXT NOT NULL CHECK (status IN ('none', 'pending', 'applied', 'rejected', 'superseded', 'failed')),
    summary     TEXT NOT NULL DEFAULT '',
    edits       TEXT NOT NULL DEFAULT '[]',
    created_at  TEXT NOT NULL,
    resolved_at TEXT,
    UNIQUE (shot_id, take_id)
);
CREATE INDEX idx_replan_proposal_project ON replan_proposal (project_id);

-- +goose Down
DROP TABLE replan_proposal;
DROP TABLE project_judge_feature;
