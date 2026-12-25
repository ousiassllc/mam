// Package avmetric is what the AI Video Judge records about the sound of a Take (judge_result.metrics.audio).
// It is a package of its own because domain is at its size limit.
package avmetric

// Status says how the evaluation of the sound of a Take ended.
type Status string

// Statuses. Everything but Evaluated means the sound was not judged, and Note says why.
const (
	Evaluated  Status = "evaluated"
	NoTrack    Status = "no_track"   // the video of the Take has no audio track
	Unreadable Status = "unreadable" // the video or its audio track could not be read
	NotHeard   Status = "not_heard"  // the Reasoning LLM did not receive or understand the sound
)

// Label is the status as the user sees it.
func (s Status) Label() string {
	switch s {
	case Evaluated:
		return "評価済み"
	case NoTrack:
		return "音声トラックなし"
	case Unreadable:
		return "音声を読み取れません"
	case NotHeard:
		return "モデルが音声を受け取れません"
	}
	return string(s)
}

// Audio is the sound of a Take as the Judge saw it.
type Audio struct {
	Status   Status `json:"status"`
	HasTrack bool   `json:"has_track"`
	// Seconds is the length of the Take's video.
	Seconds float64 `json:"seconds,omitempty"`
	// LoudnessLUFS is the integrated loudness of the track; nil when it is silent or was not measured.
	LoudnessLUFS *float64 `json:"loudness_lufs,omitempty"`
	// Transcript is what the model heard being said.
	Transcript string `json:"transcript,omitempty"`
}
