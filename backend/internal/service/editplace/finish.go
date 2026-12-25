package editplace

import (
	"fmt"
	"maps"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/agent/editor/endcard"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
)

// Finish is the Editor Agent's work on a new Rough Cut: Advance, then CoverTransitions, then DefaultMotion on the
// clips the user did not fix. With a Style Preset its effects replace the default ones. Whatever the user set by hand
// in the previous version is put back, and the required texts that leaves off the screen are laid again. kept is that
// of CoverTransitions. The notes say what was done.
func Finish(in editor.JudgeInput, kept map[string]bool, style Style) (domain.EditTimeline, []string) {
	preset, manual := style.Preset, style.manualClips()
	// The hand-set texts are there before the Editor Agent writes, so that it does not write what they show again.
	in.Timeline.Clips = slices.Clone(in.Timeline.Clips)
	for i := range in.Timeline.Clips {
		c := &in.Timeline.Clips[i]
		if old, ok := manual[c.ShotID]; ok && old.Manual.Texts {
			keepTexts(c, old)
		}
	}
	tl, notes := editor.Advance(in)
	if preset != nil {
		notes = append(notes, fmt.Sprintf("演出プリセット %s を適用", preset.Name.Label()))
	}

	keep := map[string]bool{}
	maps.Copy(keep, kept)
	joint := 0
	for i := 1; i < len(tl.Clips); i++ {
		c := &tl.Clips[i]
		if old, ok := manual[c.ShotID]; ok && old.Manual.Transition {
			c.Transition, keep[c.ShotID] = old.Transition, true
		} else if preset != nil && c.Transition.Type != editfx.TransitionCut && !in.Shots[c.ShotID].EditingFixed {
			c.Transition = domain.Transition(preset.Transitions[joint%len(preset.Transitions)])
			joint++
		}
	}
	tl, covered := editor.CoverTransitions(tl, in.Shots, keep)
	notes = append(notes, covered...)

	open := func(c domain.EditClip) bool { return !in.Shots[c.ShotID].EditingFixed }
	if preset == nil {
		if n := editor.DefaultMotion(tl.Clips, in.Template, open); n > 0 {
			notes = append(notes, fmt.Sprintf("%d クリップに緩いプッシュイン／プルアウトを付加（Motion）", n))
		}
	} else {
		for i := range tl.Clips {
			if open(tl.Clips[i]) {
				dress(&tl.Clips[i], *preset, i)
			}
		}
		tl.Style = preset.Style()
	}
	style.keepStyle(&tl.Style)
	if preset != nil && tl.Style.Overlay != (editfx.Overlay{}) {
		highlight(tl.Clips, in.Shots)
	}
	restore(tl.Clips, manual)
	// The end card comes before the texts are laid again, which have to know the card: it leaves texts and a layout set
	// by hand.
	if preset != nil && preset.EndCard(string(in.Template)) {
		notes = append(notes, endcard.Apply(&tl, in.Template, preset.Animation != "", func(i int) bool { return !open(tl.Clips[i]) })...)
	}
	if len(manual) > 0 {
		notes = append(notes, layAgain(tl, in, preset)...)
	}
	return tl, notes
}

// layAgain lays the required texts the hand-set texts left off the screen. What is added enters as the preset says and
// sits as on an end card where it lands on one; the texts of the user are not touched.
func layAgain(tl domain.EditTimeline, in editor.JudgeInput, preset *stylepreset.Preset) []string {
	had := make([]int, len(tl.Clips))
	for i, c := range tl.Clips {
		had[i] = len(c.Texts)
	}
	notes := editor.PlaceRequired(tl, in.Brief.RequiredTexts, in.Shots)
	for i := range tl.Clips {
		c := &tl.Clips[i]
		added := c.Texts[had[i]:]
		if preset != nil {
			for j := range added {
				added[j].Animation = preset.TextAnimation(added[j].Role)
			}
		}
		if c.EndCard && len(added) > 0 {
			copy(added, endcard.Arrange(added, c.Length(), preset == nil || preset.Animation != ""))
		}
	}
	return notes
}
