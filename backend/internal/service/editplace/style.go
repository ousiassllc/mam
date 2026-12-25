package editplace

import (
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/agent/editor/endcard"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Style is what a Rough Cut takes from the Style Preset setting of its Project.
type Style struct {
	// Preset is nil when the setting is unspecified.
	Preset *stylepreset.Preset
	// Previous is the latest version before this Rough Cut (zero when there is none): what the user set by hand in it
	// stays. It is only read with a preset.
	Previous domain.EditTimeline
}

// manualClips are the clips of the previous version that have something set by hand, by Shot.
func (s Style) manualClips() map[string]domain.EditClip {
	out := map[string]domain.EditClip{}
	for _, c := range s.Previous.Clips {
		if _, seen := out[c.ShotID]; !seen && c.Manual != (editfx.ClipManual{}) {
			out[c.ShotID] = c
		}
	}
	return out
}

// keepTexts puts the hand-set caption and text elements of old on c.
func keepTexts(c *domain.EditClip, old domain.EditClip) {
	c.Caption, c.Texts = old.Caption, textel.Fit(old.Texts, c.Length())
}

// finish is Finish with a preset. Whatever the user set by hand in the previous version is put back last.
func (s Style) finish(in editor.JudgeInput, kept map[string]bool) (domain.EditTimeline, []string) {
	preset, manual := *s.Preset, s.manualClips()
	// The hand-set texts are there before the Editor Agent writes, so that it does not write what they show again.
	in.Timeline.Clips = slices.Clone(in.Timeline.Clips)
	for i := range in.Timeline.Clips {
		c := &in.Timeline.Clips[i]
		if old, ok := manual[c.ShotID]; ok && old.Manual.Texts {
			keepTexts(c, old)
		}
	}
	tl, notes := editor.Advance(in)
	notes = append(notes, fmt.Sprintf("演出プリセット %s を適用", preset.Name.Label()))

	keep := map[string]bool{}
	for id, v := range kept {
		keep[id] = v
	}
	joint := 0
	for i := 1; i < len(tl.Clips); i++ {
		c := &tl.Clips[i]
		if old, ok := manual[c.ShotID]; ok && old.Manual.Transition {
			c.Transition, keep[c.ShotID] = old.Transition, true
		} else if c.Transition.Type != editfx.TransitionCut && !in.Shots[c.ShotID].EditingFixed {
			c.Transition = domain.Transition(preset.Transitions[joint%len(preset.Transitions)])
			joint++
		}
	}
	tl, covered := editor.CoverTransitions(tl, in.Shots, keep)
	notes = append(notes, covered...)

	for i := range tl.Clips {
		if !in.Shots[tl.Clips[i].ShotID].EditingFixed {
			dress(&tl.Clips[i], preset, i)
		}
	}
	tl.Style = preset.Style()
	s.keepStyle(&tl.Style)
	if tl.Style.Overlay != (editfx.Overlay{}) {
		highlight(tl.Clips, in.Shots)
	}
	if preset.EndCard(string(in.Template)) {
		notes = append(notes, endcard.Apply(&tl, in.Template, func(i int) bool {
			c := tl.Clips[i]
			old := manual[c.ShotID].Manual
			return in.Shots[c.ShotID].EditingFixed || old.Layout || old.Texts
		})...)
	}
	restore(tl.Clips, manual)
	return tl, notes
}

// dress gives clip i the camera move and the text animations of the preset.
func dress(c *domain.EditClip, preset stylepreset.Preset, i int) {
	c.Motion = preset.MotionFor(i)
	c.Texts = slices.Clone(c.Texts)
	for j := range c.Texts {
		c.Texts[j].Animation = preset.TextAnimation(c.Texts[j].Role)
	}
}

// keepStyle puts the timeline-level effects the user set by hand back on st. RichText and CaptionAnimation have no
// flag: they are the user's when they are not what the preset of the previous version gives.
func (s Style) keepStyle(st *editfx.TimelineStyle) {
	prev := s.Previous.Style
	if prev.ManualLook {
		st.Look, st.ManualLook = prev.Look, true
	}
	if prev.ManualOverlay {
		st.Overlay, st.ManualOverlay = prev.Overlay, true
	}
	if len(s.Previous.Clips) == 0 {
		return
	}
	given, _ := stylepreset.Named(stylepreset.Setting(prev.Preset))
	if prev.RichText != given.RichText {
		st.RichText = prev.RichText
	}
	if prev.CaptionAnimation != string(given.Animation) {
		st.CaptionAnimation = prev.CaptionAnimation
	}
}

// highlight marks the clips that showcase the product: the inserts showing it, else the first story clip with it. A
// clip the user fixed is not touched.
func highlight(clips []domain.EditClip, shots map[string]editor.ShotFacts) {
	open := func(c domain.EditClip) bool { return shots[c.ShotID].HasProduct && !shots[c.ShotID].EditingFixed }
	found := false
	for i, c := range clips {
		if c.Kind == domain.ClipInsert && open(c) {
			clips[i].Highlight, found = true, true
		}
	}
	if found {
		return
	}
	for i, c := range clips {
		if (c.Kind == domain.ClipMain || c.Kind == "") && open(c) {
			clips[i].Highlight = true
			return
		}
	}
}

// restore puts what the user set by hand back on the clips, with the flags that say so.
func restore(clips []domain.EditClip, manual map[string]domain.EditClip) {
	for i := range clips {
		c := &clips[i]
		old, ok := manual[c.ShotID]
		if !ok {
			continue
		}
		c.Manual = old.Manual
		if old.Manual.Motion {
			c.Motion = old.Motion
		}
		if old.Manual.Transition && i > 0 {
			c.Transition = old.Transition
		}
		if old.Manual.Texts {
			keepTexts(c, old)
		}
		if old.Manual.Layout {
			c.Crop, c.EndCard, c.Highlight = old.Crop, old.EndCard, old.Highlight
		}
	}
}

// InsertedEffects gives the clips of the additional Shots of reqs the camera move of the timeline's preset and its
// text animations; without a preset, the DefaultMotion of the template.
func InsertedEffects(clips []domain.EditClip, reqs []domain.ReshootRequest, style editfx.TimelineStyle, t domain.ProductionTemplate) {
	inserted := func(c domain.EditClip) bool {
		return slices.ContainsFunc(reqs, func(r domain.ReshootRequest) bool { return r.ShotID == c.ShotID })
	}
	preset, ok := stylepreset.Named(stylepreset.Setting(style.Preset))
	if !ok {
		editor.DefaultMotion(clips, t, inserted)
		return
	}
	for i := range clips {
		if inserted(clips[i]) {
			dress(&clips[i], preset, i)
		}
	}
}
