// Package draft is what is recorded about the two stages of generation (Issue #1305): the Takes of the draft stage are made at a low
// resolution, and only the Take the user (or the AI Video Judge) picks is promoted to the final one, by making it again at the full
// resolution or by upscaling it.
package draft

import "time"

// Stage says which stage a Take was made in. It is "" for a Take made without draft generation (or before it was recorded).
type Stage string

// Stages.
const (
	StageDraft Stage = "draft" // low resolution, to choose from
	StageFinal Stage = "final" // promoted from a draft Take
)

// Label is the name of the stage on screen ("" for none).
func (s Stage) Label() string {
	switch s {
	case StageDraft:
		return "ドラフト"
	case StageFinal:
		return "本番"
	}
	return ""
}

// Method is how a draft Take is promoted.
type Method string

// Methods.
const (
	MethodRegenerate Method = "regenerate" // the same model and Shot Spec again, at the full resolution
	MethodUpscale    Method = "upscale"    // a local video enhancement workflow (SeedVR2, then RIFE when asked)
)

// Label is the name of the method on screen ("" for none).
func (m Method) Label() string {
	switch m {
	case MethodRegenerate:
		return "再生成"
	case MethodUpscale:
		return "アップスケール"
	}
	return ""
}

// Mark is the part of take.model_parameters that records the stage of a Take and what it was promoted from.
type Mark struct {
	Stage        Stage  `json:"stage,omitempty"`
	PromotedFrom string `json:"promoted_from,omitempty"` // the draft Take this one was made from
	Method       Method `json:"promote_method,omitempty"`
	Interpolated bool   `json:"interpolated,omitempty"` // frames were added after the upscale
	// Seconds is how long making the video took; the estimate of the next one is the median of these.
	Seconds float64 `json:"generation_seconds,omitempty"`
}

// Took is the mark with the time since start.
func (m Mark) Took(start time.Time) Mark {
	m.Seconds = time.Since(start).Seconds()
	return m
}

// Title is the title of a Take card with the stage behind it.
func (m Mark) Title(title string) string {
	if l := m.Stage.Label(); l != "" {
		return title + " · " + l
	}
	return title
}
