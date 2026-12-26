package editplace

import (
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Style is what a Rough Cut takes from the Style Preset setting of its Project and from the version before.
type Style struct {
	// Preset is nil when the setting is unspecified.
	Preset *stylepreset.Preset
	// Previous is the latest version before this Rough Cut (zero when there is none): what the user set by hand in it
	// stays, with or without a preset.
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

// dress gives clip i the camera move and the text animations of the preset.
func dress(c *domain.EditClip, preset stylepreset.Preset, i int) {
	if !c.Manual.Motion {
		c.Motion = preset.MotionFor(i)
	}
	if c.Manual.Texts {
		return
	}
	c.Texts = slices.Clone(c.Texts)
	for j := range c.Texts {
		c.Texts[j].Animation = preset.TextAnimation(c.Texts[j].Role)
	}
}

// keepStyle puts the timeline-level effects the user set by hand back on st.
func (s Style) keepStyle(st *editfx.TimelineStyle) {
	prev := s.Previous.Style
	if prev.ManualLook {
		st.Look, st.ManualLook = prev.Look, true
	}
	if prev.ManualOverlay {
		st.Overlay, st.ManualOverlay = prev.Overlay, true
	}
	if prev.ManualRichText {
		st.RichText, st.ManualRichText = prev.RichText, true
	}
	if prev.ManualCaptionAnimation {
		st.CaptionAnimation, st.ManualCaptionAnimation = prev.CaptionAnimation, true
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
		c.Manual.Cut = false // the In / Out of a new Rough Cut are its own again (a fixed Editing is kept by KeepFixedClips)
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
			c.Crop, c.Highlight = old.Crop, old.Highlight
		}
		if old.Manual.EndCard {
			c.EndCard = old.EndCard
		}
	}
}

// storyLast moves the last story clip behind the additional Shots that follow it, so that a new Rough Cut with an end
// card closes on the story and not on a cutaway (what keepCardLast does when the Shots are added). It stays put when
// another clip is the card already, or the user took the card off it. It changes clips in place.
func storyLast(clips []domain.EditClip, manual map[string]domain.EditClip) {
	i := len(clips) - 1
	for i >= 0 && (clips[i].Kind == domain.ClipInsert || clips[i].Kind == domain.ClipReaction) {
		i--
	}
	if i < 0 || i == len(clips)-1 {
		return
	}
	for j, c := range clips {
		old := manual[c.ShotID]
		card := c.EndCard || old.Manual.EndCard && old.EndCard
		if j != i && card || j == i && old.Manual.EndCard && !old.EndCard {
			return
		}
	}
	story := clips[i]
	copy(clips[i:], clips[i+1:])
	clips[len(clips)-1] = story
}

// keepCardLast moves the end card back to the end when only additional Shots follow it: a card in the middle of the
// cut would have its price and call to action over a picture that goes on. A card set by hand stays where it is.
func keepCardLast(clips []domain.EditClip, inserted func(domain.EditClip) bool) {
	i := slices.IndexFunc(clips, func(c domain.EditClip) bool { return c.EndCard && !c.Manual.EndCard })
	if i < 0 || i == len(clips)-1 || slices.ContainsFunc(clips[i+1:], func(c domain.EditClip) bool { return !inserted(c) }) {
		return
	}
	card := clips[i]
	copy(clips[i:], clips[i+1:])
	clips[len(clips)-1] = card
}

// InsertedEffects gives the clips of the additional Shots of reqs the camera move of the timeline's preset and its
// text animations; without a preset, the DefaultMotion of the template. moves reports whether the Take of reqs[i]
// already moves the camera: a product commercial adds no second move to it.
func InsertedEffects(clips []domain.EditClip, reqs []domain.ReshootRequest, style editfx.TimelineStyle, t domain.ProductionTemplate, moves func(i int) bool) {
	inserted := func(c domain.EditClip) bool {
		return slices.ContainsFunc(reqs, func(r domain.ReshootRequest) bool { return r.ShotID == c.ShotID })
	}
	twice := func(c domain.EditClip) bool {
		i := slices.IndexFunc(reqs, func(r domain.ReshootRequest) bool { return r.ShotID == c.ShotID })
		return t == domain.TemplateProductCM && i >= 0 && moves(i)
	}
	preset, ok := stylepreset.Named(stylepreset.Setting(style.Preset))
	if !ok {
		editor.DefaultMotion(clips, t, func(c domain.EditClip) bool { return inserted(c) && !twice(c) })
	} else {
		for i := range clips {
			if inserted(clips[i]) {
				dress(&clips[i], preset, i)
				if twice(clips[i]) {
					clips[i].Motion = editfx.Motion{}
				}
			}
		}
	}
	keepCardLast(clips, inserted)
}
