package domain

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Limits of the Edit Timeline.
const (
	// MinClipSeconds is the shortest clip (Timing).
	MinClipSeconds = 0.5
	// MaxTransitionSeconds is the longest transition that can be asked for.
	MaxTransitionSeconds = 2.0
	// DefaultTransitionSeconds is the length of the fade Rough Cut puts between Scenes.
	DefaultTransitionSeconds = 0.25
	// MaxClips bounds the number of clips of a timeline.
	MaxClips = 200
)

// ClipKind tells the story clips of the Edit Timeline from the cutaways added in editing.
type ClipKind string

// Clip kinds. Insert and reaction clips are Shots used as a cutaway: the additional Shots of the
// Reshoot Loop become one of them.
const (
	ClipMain     ClipKind = "main"
	ClipInsert   ClipKind = "insert"
	ClipReaction ClipKind = "reaction"
)

// ClipKinds lists every valid ClipKind.
func ClipKinds() []ClipKind { return []ClipKind{ClipMain, ClipInsert, ClipReaction} }

// Valid reports whether k is a known kind.
func (k ClipKind) Valid() bool { return slices.Contains(ClipKinds(), k) }

// Transition is the switch from the previous clip into this one.
type Transition struct {
	Type    editfx.TransitionType `json:"type"`
	Seconds float64               `json:"seconds"`
}

// EditClip is one Shot of the Edit Timeline: the part of its Take from In to Out, and the
// transition into it (Shot Selection, Cut Point, Timing, Transition).
type EditClip struct {
	ShotID string `json:"shot_id"`
	TakeID string `json:"take_id"`
	// Kind is what the clip is: the story (ClipMain, the default), a cutaway (ClipInsert) or a
	// reaction (ClipReaction) (F-18 Advanced: Reaction Shot, Insert Shot).
	Kind ClipKind `json:"kind,omitempty"`
	// Caption is the text shown over the clip ("" for none) (F-18 Advanced: Caption).
	Caption string `json:"caption,omitempty"`
	// Texts are the text elements placed on the clip.
	Texts []textel.Element `json:"texts,omitempty"`
	// SourceSeconds is the length of the Take file (0 when unknown); Out never needs to exceed it.
	SourceSeconds float64    `json:"source_seconds,omitempty"`
	In            float64    `json:"in_point"`
	Out           float64    `json:"out_point"`
	Transition    Transition `json:"transition"`
	// Motion is the slow camera move of the picture (zero for none).
	Motion editfx.Motion `json:"motion,omitzero"`
	// Crop, EndCard (laid out as the closing card) and Highlight (a product showcase the overlay covers) are the layout.
	Crop      editfx.Crop `json:"crop,omitzero"`
	EndCard   bool        `json:"end_card,omitempty"`
	Highlight bool        `json:"highlight,omitempty"`
	// SyncedAt is the second of the video a sync to the sound set the cut point into the clip to (0: none): the sync
	// does not move a cut point that is still there.
	SyncedAt float64           `json:"synced_at,omitempty"`
	Manual   editfx.ClipManual `json:"manual,omitzero"`
}

// Length is the duration of the clip in seconds.
func (c EditClip) Length() float64 { return c.Out - c.In }

// shorterThan: length < min with the screen's 1e-9 slack (0.563 - 0.063 and 0.7 - 0.4 are just under 0.5 / 0.3 as float64).
func shorterThan(length, min float64) bool { return length < min-1e-9 }

// TooShort reports whether the clip is shorter than MinClipSeconds.
func (c EditClip) TooShort() bool { return shorterThan(c.Length(), MinClipSeconds) }

// EditTimeline is the sequence of clips of a Rough Cut (edit_timeline_version.timeline).
type EditTimeline struct {
	Clips []EditClip           `json:"clips"`
	Style editfx.TimelineStyle `json:"style,omitzero"`
}

// ErrInvalidTimeline marks a timeline the editor must not save.
var ErrInvalidTimeline = errors.New("invalid edit timeline")

func invalidTimeline(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidTimeline, fmt.Sprintf(format, args...))
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Normalize fixes what has one right value (a cut has no length, the first clip has no
// transition) and validates the rest. It returns a copy.
func (t EditTimeline) Normalize() (EditTimeline, error) {
	if len(t.Clips) == 0 {
		return EditTimeline{}, invalidTimeline("タイムラインにクリップがありません")
	}
	if len(t.Clips) > MaxClips {
		return EditTimeline{}, invalidTimeline("クリップは最大 %d 個までです", MaxClips)
	}
	style, ok := t.Style.Normalize()
	if !ok {
		return EditTimeline{}, invalidTimeline("ルックまたはオーバーレイが正しくありません")
	}
	out := EditTimeline{Clips: make([]EditClip, len(t.Clips)), Style: style}
	for i, c := range t.Clips {
		if c.ShotID == "" || c.TakeID == "" {
			return EditTimeline{}, invalidTimeline("クリップ %d に Shot または Take が指定されていません", i+1)
		}
		if !finite(c.In) || !finite(c.Out) || c.In < 0 || c.TooShort() {
			return EditTimeline{}, invalidTimeline("クリップ %d は %.1f 秒以上の区間にしてください", i+1, MinClipSeconds)
		}
		if c.SourceSeconds > 0 && c.Out > c.SourceSeconds+0.05 {
			return EditTimeline{}, invalidTimeline("クリップ %d の終了点が Take の長さ（%.1f 秒）を超えています", i+1, c.SourceSeconds)
		}
		kind := c.Kind
		if kind == "" {
			kind = ClipMain
		}
		if !kind.Valid() {
			return EditTimeline{}, invalidTimeline("クリップ %d の種類が正しくありません: %s", i+1, kind)
		}
		caption, texts, err := textel.Normalize(c.Caption, c.Texts, c.Length())
		if err != nil {
			return EditTimeline{}, invalidTimeline("クリップ %d の%s", i+1, err)
		}
		if c.Transition.Type == "" {
			c.Transition.Type = editfx.TransitionCut
		}
		if !c.Transition.Type.Valid() {
			return EditTimeline{}, invalidTimeline("クリップ %d の Transition が正しくありません: %s", i+1, c.Transition.Type)
		}
		switch {
		case i == 0 || c.Transition.Type == editfx.TransitionCut:
			c.Transition = Transition{Type: editfx.TransitionCut}
		case !finite(c.Transition.Seconds) || c.Transition.Seconds <= 0 || c.Transition.Seconds > MaxTransitionSeconds:
			return EditTimeline{}, invalidTimeline("クリップ %d の Transition は 0 秒より長く %.0f 秒以下にしてください", i+1, MaxTransitionSeconds)
		}
		motion, ok := c.Motion.Normalize()
		if !ok {
			return EditTimeline{}, invalidTimeline("クリップ %d の Motion が正しくありません（種類: none / push_in / pull_out / pan_left / pan_right、量: 0 より大きく %.1f 以下、イージング: smooth / linear）", i+1, editfx.MaxMotionAmount)
		}
		crop, ok := c.Crop.Normalize()
		if !ok {
			return EditTimeline{}, invalidTimeline("クリップ %d の Crop が正しくありません", i+1)
		}
		c.Kind, c.Caption, c.Texts, c.Motion, c.Crop = kind, caption, texts, motion, crop
		out.Clips[i] = c
	}
	return out, nil
}

// TakeIDs are the Takes the clips play.
func (t EditTimeline) TakeIDs() []string {
	ids := make([]string, len(t.Clips))
	for i, c := range t.Clips {
		ids[i] = c.TakeID
	}
	return ids
}

// OverlapSeconds is how long clip i overlaps the clip before it: the transition length, capped
// at half of the shorter of the two clips so that no clip is used up by its two transitions.
func (t EditTimeline) OverlapSeconds(i int) float64 {
	if i <= 0 || i >= len(t.Clips) || t.Clips[i].Transition.Type == editfx.TransitionCut {
		return 0
	}
	return min(t.Clips[i].Transition.Seconds, t.Clips[i-1].Length()/2, t.Clips[i].Length()/2)
}

// Starts is the time each clip begins at in the finished video.
func (t EditTimeline) Starts() []float64 {
	starts := make([]float64, len(t.Clips))
	at := 0.0
	for i, c := range t.Clips {
		at -= t.OverlapSeconds(i)
		starts[i] = max(at, 0)
		at += c.Length()
	}
	return starts
}

// Duration is the length of the finished video.
func (t EditTimeline) Duration() float64 {
	if len(t.Clips) == 0 {
		return 0
	}
	last := len(t.Clips) - 1
	return t.Starts()[last] + t.Clips[last].Length()
}

// EditTimelineVersion is one row of edit_timeline_version. Every edit appends a version.
type EditTimelineVersion struct {
	ID string
	// ProjectID and BranchID say whose timeline it is; BranchID is "" for the trunk. Every Branch
	// has its own series of versions.
	ProjectID     string
	BranchID      string
	VersionNumber int
	Timeline      EditTimeline
	CreatedAt     time.Time
}

// EditorVerdict is the result of the Editor Judge (editor_judge_result.result).
type EditorVerdict string

// Editor Judge verdicts. NeedShot is missing material (F-19): the editor cannot fix it, so the
// Director is asked for an additional Shot (Editor → Reshoot Loop).
const (
	EditorPass     EditorVerdict = "pass"
	EditorReEdit   EditorVerdict = "re_edit"
	EditorNeedShot EditorVerdict = "need_shot"
)

// Limits of an additional Shot the Editor Judge asks for.
const (
	// MaxShotNeeds bounds the additional Shots one Editor Judge run asks for.
	MaxShotNeeds = 3
	// MinNeedSeconds and MaxNeedSeconds bound the length of an additional Shot.
	MinNeedSeconds = 1.0
	MaxNeedSeconds = 8.0
	// DefaultNeedSeconds is the length used when the Judge did not name one.
	DefaultNeedSeconds = 2.0
)

// ShotNeed is the additional Shot the Editor Judge asks the Director for: what is missing (a
// reaction, an insert such as the product hero shot), where in the cut it goes and how long it is.
type ShotNeed struct {
	// Kind is ClipReaction or ClipInsert: what the clip made of the new Shot will be.
	Kind ClipKind `json:"kind"`
	// AfterClip is the 1-based clip of the timeline the new Shot follows.
	AfterClip       int     `json:"after_clip"`
	Objective       string  `json:"objective"`
	DurationSeconds float64 `json:"duration_seconds"`
}

// Valid reports whether the need can be acted on for a timeline of clips clips.
func (n ShotNeed) Valid(clips int) bool {
	return (n.Kind == ClipReaction || n.Kind == ClipInsert) && n.AfterClip >= 1 && n.AfterClip <= clips &&
		strings.TrimSpace(n.Objective) != "" && finite(n.DurationSeconds) && n.DurationSeconds >= 0 && n.DurationSeconds <= MaxNeedSeconds
}

// Seconds is the length of the additional Shot: the one asked for, at least MinNeedSeconds, or
// DefaultNeedSeconds when none was asked for.
func (n ShotNeed) Seconds() float64 {
	if n.DurationSeconds <= 0 {
		return DefaultNeedSeconds
	}
	return math.Max(n.DurationSeconds, MinNeedSeconds)
}

// EditorFinding is one thing the Editor Judge found wrong, with the edit that fixes it. A finding
// that no edit can fix (missing material) carries the Shot that would.
type EditorFinding struct {
	// ClipIndex is the 1-based position of the clip (0: the timeline as a whole).
	ClipIndex int    `json:"clip_index"`
	Issue     string `json:"issue"`
	Action    string `json:"action"`
	// Need is the additional Shot to ask the Director for; nil for a finding an edit fixes.
	Need *ShotNeed `json:"need_shot,omitempty"`
}

// EditorJudgeResult is one row of editor_judge_result.
type EditorJudgeResult struct {
	ID                    string
	EditTimelineVersionID string
	Verdict               EditorVerdict
	Findings              []EditorFinding
	CreatedAt             time.Time
}
