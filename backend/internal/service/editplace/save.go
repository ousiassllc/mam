package editplace

import (
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// SaveRequest is an edited timeline as a client sends it. The layout of a clip and the style of the timeline are
// optional: what a client omits stays as in the version it edited. The manual flags a client sends are not read.
type SaveRequest struct {
	Clips []SaveClip `json:"clips"`
	Style SaveStyle  `json:"style"`
}

// SaveClip is a clip to save. Crop, EndCard and Highlight shadow those of the EditClip: nil is "omitted".
type SaveClip struct {
	domain.EditClip
	Crop      *editfx.Crop `json:"crop"`
	EndCard   *bool        `json:"end_card"`
	Highlight *bool        `json:"highlight"`
}

// SaveStyle is the style of the timeline to save; nil is "omitted". The preset is the Rough Cut's, not the client's.
type SaveStyle struct {
	Look             *editfx.Look    `json:"look"`
	Overlay          *editfx.Overlay `json:"overlay"`
	RichText         *bool           `json:"rich_text"`
	CaptionAnimation *string         `json:"caption_animation"`
}

// TakeIDs are the Takes the clips play.
func (r SaveRequest) TakeIDs() []string {
	ids := make([]string, len(r.Clips))
	for i, c := range r.Clips {
		ids[i] = c.TakeID
	}
	return ids
}

// baseClips finds the clip of the edited version each clip of the request came from: the clips of a Shot in order.
func baseClips(base domain.EditTimeline) func(shotID string) (domain.EditClip, bool) {
	byShot := map[string][]domain.EditClip{}
	for _, c := range base.Clips {
		byShot[c.ShotID] = append(byShot[c.ShotID], c)
	}
	return func(shotID string) (domain.EditClip, bool) {
		left := byShot[shotID]
		if len(left) == 0 {
			return domain.EditClip{Transition: domain.Transition{Type: editfx.TransitionCut}}, false
		}
		byShot[shotID] = left[1:]
		return left[0], true
	}
}

func or[T any](v *T, fallback T) T {
	if v != nil {
		return *v
	}
	return fallback
}

// Timeline is the request as a timeline, what it omits taken from base. It is not normalized yet.
func (r SaveRequest) Timeline(base domain.EditTimeline) domain.EditTimeline {
	find := baseClips(base)
	out := domain.EditTimeline{Clips: make([]domain.EditClip, len(r.Clips)), Style: base.Style}
	for i, c := range r.Clips {
		old, _ := find(c.ShotID)
		clip := c.EditClip
		clip.Crop, clip.EndCard, clip.Highlight = or(c.Crop, old.Crop), or(c.EndCard, old.EndCard), or(c.Highlight, old.Highlight)
		clip.Manual, clip.Synced = old.Manual, old.Synced
		out.Clips[i] = clip
	}
	s := &out.Style
	s.Look, s.Overlay = or(r.Style.Look, s.Look), or(r.Style.Overlay, s.Overlay)
	s.RichText, s.CaptionAnimation = or(r.Style.RichText, s.RichText), or(r.Style.CaptionAnimation, s.CaptionAnimation)
	return out
}

// MarkManual flags, in the normalized tl, what differs from base: the user set it by hand. The flags of base stay.
func MarkManual(tl *domain.EditTimeline, base domain.EditTimeline) {
	find := baseClips(base)
	before := map[string]string{} // the Shot in front of each Shot in base
	for i := 1; i < len(base.Clips); i++ {
		before[base.Clips[i].ShotID] = base.Clips[i-1].ShotID
	}
	for i := range tl.Clips {
		c := &tl.Clips[i]
		old, _ := find(c.ShotID)
		m := &c.Manual
		m.Motion = m.Motion || c.Motion != old.Motion
		m.Cut = m.Cut || c.In != old.In || c.Out != old.Out
		// Another clip before it makes it another cut point, which nothing was set to yet.
		c.Synced = c.Synced && i > 0 && before[c.ShotID] == tl.Clips[i-1].ShotID
		// The first clip has no transition: becoming the first is not choosing a cut.
		m.Transition = m.Transition || (i > 0 && c.Transition != old.Transition)
		m.Texts = m.Texts || c.Caption != old.Caption || !slices.Equal(c.Texts, textel.Fit(old.Texts, c.Length()))
		m.EndCard = m.EndCard || c.EndCard != old.EndCard
		m.Layout = m.Layout || m.EndCard || c.Crop != old.Crop || c.Highlight != old.Highlight
	}
	tl.Style.ManualLook = base.Style.ManualLook || tl.Style.Look != base.Style.Look
	tl.Style.ManualOverlay = base.Style.ManualOverlay || tl.Style.Overlay != base.Style.Overlay
	tl.Style.ManualRichText = base.Style.ManualRichText || tl.Style.RichText != base.Style.RichText
	tl.Style.ManualCaptionAnimation = base.Style.ManualCaptionAnimation || tl.Style.CaptionAnimation != base.Style.CaptionAnimation
}
