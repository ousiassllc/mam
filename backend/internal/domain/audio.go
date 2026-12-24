package domain

import (
	"slices"
	"time"
)

// Audio models. The values are the canonical identifiers of spec/architecture/model-adapters.md §6, stored in cost_ledger_entry.provider.
const (
	ModelElevenLabsTTS   ModelName = "elevenlabs-tts"
	ModelGPTSoVITSTTS    ModelName = "gpt-sovits-tts" // the local voice: no API cost, but the ledger keeps the line
	ModelElevenLabsMusic ModelName = "elevenlabs-music"
	ModelElevenLabsSFX   ModelName = "elevenlabs-sfx"
	ModelSyncLabs        ModelName = "sync-labs"
	ModelMuseTalk        ModelName = "musetalk-1.5" // the local Lip Sync: no API cost, but the ledger keeps the clip
)

// MaxSpeakerRunes bounds the speaker name of a cloned voice.
const MaxSpeakerRunes = 20

// AudioLayer is one layer of the Audio Timeline (spec/spec.md §18).
type AudioLayer string

// Audio layers. LayerLipSync is not a sound: it only names the Lip Sync step where a skipped
// optional step is reported.
const (
	LayerDialogue  AudioLayer = "dialogue"
	LayerNarration AudioLayer = "narration"
	LayerBGM       AudioLayer = "bgm"
	LayerSE        AudioLayer = "se"
	LayerFoley     AudioLayer = "foley"
	LayerAmbience  AudioLayer = "ambience"
	LayerLipSync   AudioLayer = "lip_sync"
)

// PlannedLayers lists the layers the Audio Director plans from the Scene Emotion and the editing
// tempo (the spoken layers come from the script).
func PlannedLayers() []AudioLayer { return []AudioLayer{LayerBGM, LayerSE, LayerAmbience, LayerFoley} }

// Model is the model that makes the layer.
func (l AudioLayer) Model() ModelName {
	switch l {
	case LayerDialogue, LayerNarration:
		return ModelElevenLabsTTS
	case LayerBGM:
		return ModelElevenLabsMusic
	case LayerSE, LayerFoley, LayerAmbience:
		return ModelElevenLabsSFX
	case LayerLipSync:
		return ModelSyncLabs
	}
	return ""
}

// MixGainDB is the level of the layer in the mix relative to its source, in dB: the speech stays as
// it is, the rest sits below it.
func (l AudioLayer) MixGainDB() float64 {
	switch l {
	case LayerBGM:
		return -16
	case LayerAmbience:
		return -22
	case LayerSE:
		return -8
	case LayerFoley:
		return -12
	}
	return 0
}

// AudioScope is what the Quality Policy pays for in Audio Production: the layers that are made and
// whether the picture gets Lip Sync. Dialogue and Narration are always made.
type AudioScope struct {
	Planned []AudioLayer
	LipSync bool
	// LipSyncModel is the Sync Labs model of the Lip Sync.
	LipSyncModel string
}

// Has reports whether the scope makes the planned layer.
func (s AudioScope) Has(l AudioLayer) bool { return slices.Contains(s.Planned, l) }

// AudioScopeOf is the scope of the Quality Policy: FAST adds only BGM to the speech, BALANCED adds
// SE and Ambience, MAX QUALITY adds Foley and Lip Sync (with the most capable Sync Labs model).
func AudioScopeOf(q QualityPolicy) AudioScope {
	switch q {
	case QualityFast:
		return AudioScope{Planned: []AudioLayer{LayerBGM}}
	case QualityMaxQuality:
		return AudioScope{Planned: PlannedLayers(), LipSync: true, LipSyncModel: "sync-3"}
	}
	return AudioScope{Planned: []AudioLayer{LayerBGM, LayerSE, LayerAmbience}}
}

// AudioModeDirector marks an Audio Timeline the Audio Director made (layers planned from the Scene
// Emotion and the editing tempo). A timeline of the simple Audio Production of M1 has no mode.
const AudioModeDirector = "director"

// Editing tempo of a Scene, from the average length of its clips.
const (
	TempoFast   = "fast"
	TempoMedium = "medium"
	TempoSlow   = "slow"
)

// TempoOf classifies the average clip length of a Scene: under 2.5 s is fast, over 5 s is slow.
func TempoOf(avgClipSeconds float64) string {
	switch {
	case avgClipSeconds <= 0:
		return TempoMedium
	case avgClipSeconds < 2.5:
		return TempoFast
	case avgClipSeconds > 5:
		return TempoSlow
	}
	return TempoMedium
}

// AudioScene is what the Audio Director read of a Scene of the cut: where it sits in the video, how
// fast it is edited and the emotion it judged the Scene to have.
type AudioScene struct {
	// Index is the 1-based position of the Scene in the story.
	Index          int     `json:"index"`
	Title          string  `json:"title,omitempty"`
	Start          float64 `json:"start_seconds"`
	End            float64 `json:"end_seconds"`
	Tempo          string  `json:"tempo"`
	Emotion        string  `json:"emotion,omitempty"`
	Clips          int     `json:"clips"`
	AvgClipSeconds float64 `json:"avg_clip_seconds"`
}

// LipSyncClip is a clip of the Edit Timeline whose picture was redone by Lip Sync: Path is the
// lip-synced video (relative to the assets directory) and replaces the clip's Take at export.
type LipSyncClip struct {
	// ClipIndex is the 1-based clip of the Edit Timeline.
	ClipIndex       int       `json:"clip_index"`
	TakeID          string    `json:"take_id"`
	Path            string    `json:"path"`
	DurationSeconds float64   `json:"duration_seconds"`
	Model           ModelName `json:"model"`
}

// Reasons an optional step of the Audio Director was left out.
const (
	SkipPolicy = "policy" // the Quality Policy does not pay for it
	SkipBudget = "budget" // the budget ceiling would be exceeded
	SkipError  = "error"  // the provider or the planner failed
)

// SkippedAudio is an optional layer or step the Audio Director left out, and why.
type SkippedAudio struct {
	Layer  AudioLayer `json:"layer"`
	Prompt string     `json:"prompt,omitempty"`
	Reason string     `json:"reason"`
	Detail string     `json:"detail,omitempty"`
}

// VoiceClone is a cloned voice that speaks the lines of one speaker of a Project (ElevenLabs instant cloning).
type VoiceClone struct {
	ID        string
	ProjectID string
	// Speaker is the name the script gives the speaker ("美咲").
	Speaker string
	Name    string
	// VoiceID is the ElevenLabs voice.
	VoiceID   string
	CreatedAt time.Time
}

// AudioClip is one sound placed on the Audio Timeline: a spoken line (Layer dialogue / narration;
// empty Layer is a line of the simple Audio Production of M1) or a sound the Audio Director made.
type AudioClip struct {
	VoiceLine
	Layer AudioLayer `json:"layer,omitempty"`
	// Prompt is what the sound was generated from (BGM, SE, Foley, Ambience).
	Prompt string    `json:"prompt,omitempty"`
	Model  ModelName `json:"model,omitempty"`
	// Path is the audio file, relative to the assets directory.
	Path         string  `json:"path"`
	StartSeconds float64 `json:"start_seconds"`
	// DurationSeconds is how long the clip plays on the timeline.
	DurationSeconds float64 `json:"duration_seconds"`
	// Loop repeats a shorter file until DurationSeconds (Ambience).
	Loop bool `json:"loop,omitempty"`
	// GainDB is the level of the clip in the mix relative to its file.
	GainDB float64 `json:"gain_db,omitempty"`
}

// End is the second the clip stops at.
func (c AudioClip) End() float64 { return c.StartSeconds + c.DurationSeconds }

// LayerOf is the layer of the clip; a line of M1 (no layer) is named by its kind.
func (c AudioClip) LayerOf() AudioLayer {
	switch {
	case c.Layer != "":
		return c.Layer
	case c.Kind == VoiceNarration:
		return LayerNarration
	}
	return LayerDialogue
}

// DefaultTargetLUFS is the integrated loudness the mix is normalized to (SNS delivery).
const DefaultTargetLUFS = -14.0

// AudioTimeline is what audio_timeline_version.timeline stores: the clips of every layer, what the
// Audio Director read of the Scenes, and the mastered mix. A timeline of the simple Audio Production
// of M1 (Mode "") holds only the spoken lines.
type AudioTimeline struct {
	// Mode is AudioModeDirector for a timeline the Audio Director made.
	Mode string `json:"mode,omitempty"`
	// EditTimelineID is the Edit Timeline version the audio was made for.
	EditTimelineID string      `json:"edit_timeline_id"`
	Clips          []AudioClip `json:"clips"`
	// SpeechExpected is true when the script has lines to speak.
	SpeechExpected bool `json:"speech_expected"`
	// Quality is the Quality Policy the layers were chosen under.
	Quality QualityPolicy `json:"quality,omitempty"`
	// Scenes is what the Audio Director read of each Scene (emotion, tempo).
	Scenes []AudioScene `json:"scenes,omitempty"`
	// LipSync are the clips whose picture was redone by Lip Sync.
	LipSync []LipSyncClip `json:"lip_sync,omitempty"`
	// Skipped are the optional layers and steps that were left out, and why.
	Skipped []SkippedAudio `json:"skipped,omitempty"`
	// EstimatedCost is what the Audio Director's provider calls cost in USD (the cost ledger holds the entries).
	EstimatedCost float64 `json:"estimated_cost,omitempty"`
	// MixPath is the mastered audio, relative to the assets directory ("" when there is no sound).
	MixPath         string  `json:"mix_path,omitempty"`
	DurationSeconds float64 `json:"duration_seconds"`
	TargetLUFS      float64 `json:"target_lufs"`
	// MeasuredLUFS is the integrated loudness of the mix after normalization.
	MeasuredLUFS float64 `json:"measured_lufs,omitempty"`
	TruePeakDB   float64 `json:"true_peak_db,omitempty"`
}

// Count is the number of clips of the layer.
func (t AudioTimeline) Count(l AudioLayer) int {
	n := 0
	for _, c := range t.Clips {
		if c.LayerOf() == l {
			n++
		}
	}
	return n
}

// SpeechLines is the number of spoken lines (Dialogue and Narration).
func (t AudioTimeline) SpeechLines() int { return t.Count(LayerDialogue) + t.Count(LayerNarration) }

// AudioTimelineVersion is one row of audio_timeline_version. BranchID is the Branch the timeline
// belongs to ("" for the trunk).
type AudioTimelineVersion struct {
	ID            string
	ProjectID     string
	BranchID      string
	VersionNumber int
	Timeline      AudioTimeline
	CreatedAt     time.Time
}

// CurrentFor reports whether the audio was made for the Edit Timeline version editID, the latest one
// of its series. A nil audio (none made) is not current. An export of the series is refused (409)
// unless it holds, and the export button of the editor panel is drawn from the same answer.
func (a *AudioTimelineVersion) CurrentFor(editID string) bool {
	return a != nil && editID != "" && a.Timeline.EditTimelineID == editID
}
