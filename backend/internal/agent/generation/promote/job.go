// Package promote finishes a draft Take (Issue #1305): it says what a promotion is (Job) and runs the upscale of one. Making a Take again at
// the full resolution is the Generation Orchestrator's (generation.Orchestrator.Promote), which runs every promotion as a job of the Shot.
package promote

import (
	"encoding/json"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
)

// Job is one promotion, worked out and checked before it is queued.
type Job struct {
	TakeID string       `json:"take_id"` // the draft Take
	Method draft.Method `json:"method"`
	// PromptVersionID, Model and Lineage are those of the draft Take, which the promoted Take keeps.
	PromptVersionID string             `json:"prompt_version_id"`
	Model           domain.ModelName   `json:"model"`
	Lineage         domain.TakeLineage `json:"lineage"`
	// Target is the model and resolution of a regeneration, Seconds the length of its clip; an upscale uses its Resolution only.
	Target  modeladapter.VideoTarget `json:"target"`
	Seconds float64                  `json:"seconds"`
	// Spec is the Shot Spec snapshot the draft Take was made from (a regeneration).
	Spec json.RawMessage `json:"spec,omitempty"`
	// SourcePath is the file of the draft Take under the assets directory, Scale how much larger its sides get, Upscaler the workflow that
	// does it and Interpolator the one that adds frames after it ("" for none); an upscale only.
	SourcePath   string           `json:"source_path,omitempty"`
	Scale        float64          `json:"scale,omitempty"`
	Upscaler     domain.ModelName `json:"upscaler,omitempty"`
	Interpolator domain.ModelName `json:"interpolator,omitempty"`
}

// Mark is the mark of the promoted Take.
func (j Job) Mark() draft.Mark {
	return draft.Mark{Stage: draft.StageFinal, PromotedFrom: j.TakeID, Method: j.Method, Interpolated: j.Interpolator != ""}
}
