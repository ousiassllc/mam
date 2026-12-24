// Package promote finishes a draft Take (Issue #1305): it says what a promotion is (Job) and runs the upscale of one. Making a Take again at
// the full resolution is the Generation Orchestrator's (generation.Orchestrator.Promote), which runs every promotion as a job of the Shot.
package promote

import (
	"encoding/json"
	"fmt"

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

// Card is the Take card of an upscaled Take of the Shot named label (a regenerated one has the card of its generation).
func (j Job) Card(label, shotID, takeID string) domain.ChatMessage {
	return domain.ChatMessage{
		Role: domain.RoleAssistant, Kind: domain.KindTake, RefID: takeID,
		Content: domain.EncodeTakeCardBody(domain.TakeCardBody{
			Title:   j.Mark().Title(fmt.Sprintf("%s · %sで仕上げた Take", label, j.Method.Label())),
			Summary: fmt.Sprintf("%s（%s・%.0f 秒）", j.Model, j.Target.Resolution, j.Seconds),
			ShotID:  shotID, VideoURL: domain.TakeVideoURL(takeID), PosterURL: domain.TakeThumbnailURL(takeID),
		}),
	}
}

// CutNotice says that an Edit Timeline made before a promotion still plays the draft: its clips name their Takes.
func CutNotice(label string) domain.ChatMessage {
	return domain.ChatMessage{Role: domain.RoleAssistant, Kind: domain.KindText, Content: label + " は仕上げた Take を採用しました。編集タイムラインを作成済みの場合はドラフトのままなので、書き出す前に Rough Cut を作り直してください（Editing が MANUAL / LOCK でないクリップの手直しは作り直されます）。"}
}

// Mark is the mark of the promoted Take.
func (j Job) Mark() draft.Mark {
	return draft.Mark{Stage: draft.StageFinal, PromotedFrom: j.TakeID, Method: j.Method, Interpolated: j.Interpolator != ""}
}
