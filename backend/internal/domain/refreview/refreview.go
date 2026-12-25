// Package refreview is what the quality gate of the References found about one image, kept with the Reference
// (the Generation Trace and the chat card show it).
package refreview

import (
	"fmt"
	"strings"
)

// Status is the outcome of the gate.
type Status string

// Statuses.
const (
	Passed     Status = "passed"
	Unsure     Status = "unsure"     // passed, but the model was not confident: look at it
	Unreviewed Status = "unreviewed" // the decision model could not be called: the image is used as it is
	Fallback   Status = "fallback"   // every attempt was rejected: the supplied photo is used
)

// Review is the record of the gate.
type Review struct {
	Status Status `json:"status"`
	// Attempts is the number of images generated.
	Attempts int `json:"attempts"`
	// Reasons is what was wrong with the rejected attempts.
	Reasons []string `json:"reasons,omitempty"`
	Model   string   `json:"model,omitempty"`
}

// Summary is the record in one sentence ("" for no review).
func (r *Review) Summary() string {
	if r == nil {
		return ""
	}
	why := strings.Join(r.Reasons, "・")
	switch r.Status {
	case Passed:
		if r.Attempts > 1 {
			return fmt.Sprintf("品質ゲート: %d回目で合格（不一致: %s）", r.Attempts, why)
		}
		return "品質ゲート: 合格"
	case Unsure:
		return "品質ゲート: 確信度が低いため通しました。支給写真と見比べてください"
	case Unreviewed:
		return "品質ゲート: 審査できませんでした（生成画像をそのまま使います）"
	case Fallback:
		return fmt.Sprintf("品質ゲート: %d回生成しても通らず、支給写真を使います（不一致: %s）", r.Attempts, why)
	}
	return ""
}

// Suffix is Summary as it follows a model name ("" for no review).
func (r *Review) Suffix() string {
	if r == nil {
		return ""
	}
	return "・" + r.Summary()
}
