// Package replan is the data of a proposal to bring the Shots that follow an adopted Take in line with what
// the Take shows. It depends on nothing; the rules are agent/replan/rules.
package replan

import "encoding/json"

// Status is replan_proposal.status.
type Status string

// Statuses. None records a Take that needed no change, Failed one that could not be looked at.
const (
	StatusNone       Status = "none"
	StatusPending    Status = "pending"
	StatusApplied    Status = "applied"
	StatusRejected   Status = "rejected"
	StatusSuperseded Status = "superseded"
	StatusFailed     Status = "failed"
)

// Field names what an Edit changes.
type Field string

// Fields: the script of the Scene and the Shot, the length of the Shot, its storyboard frame and the
// parts of its Canonical Shot Spec.
const (
	FieldSceneObjective Field = "scene.objective"
	FieldObjective      Field = "objective"
	FieldDuration       Field = "duration"
)

// Edit is one change of a following Shot: the value the proposal was made from and the new one.
type Edit struct {
	ShotID string          `json:"shot_id"`
	Label  string          `json:"label"` // "Scene 1 / Shot 2", as it was when proposed
	Field  Field           `json:"field"`
	From   json.RawMessage `json:"from"`
	To     json.RawMessage `json:"to"`
	Reason string          `json:"reason,omitempty"`
}

// Proposal is a row of replan_proposal.
type Proposal struct {
	ID, ProjectID, ShotID, TakeID string
	Status                        Status
	Summary                       string
	Edits                         []Edit
}

// Result is a Shot with the edits applied.
type Result struct {
	SceneObjective, Objective string
	Duration                  float64
	ShotSpec                  json.RawMessage
	Applied                   []Edit
	// Skipped are the edits left out: LOCKed, changed since the proposal, or not a usable value.
	Skipped []Edit
}
