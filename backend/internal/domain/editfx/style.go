package editfx

import (
	"math"
	"slices"
)

// LookTone is the colour direction of a Look.
type LookTone string

// Look tones; "" is neutral.
const (
	ToneNeutral LookTone = ""
	ToneWarm    LookTone = "warm"
	ToneCool    LookTone = "cool"
)

// Look is the colour grade put on the picture of every clip, under the texts. The strengths are shares (0 to 1) of
// the most the renderer applies, which is mild enough to keep the colour of a product. The zero value is no look.
type Look struct {
	Color    float64  `json:"color,omitempty"`
	Vignette float64  `json:"vignette,omitempty"`
	Glow     float64  `json:"glow,omitempty"`
	Tone     LookTone `json:"tone,omitempty"`
}

// share reports whether v is a finite number from 0 to 1.
func share(v float64) bool { return !math.IsNaN(v) && v >= 0 && v <= 1 }

// Normalize gives no look its one form; false when it is not valid.
func (l Look) Normalize() (Look, bool) {
	ok := share(l.Color) && share(l.Vignette) && share(l.Glow) && slices.Contains([]LookTone{ToneNeutral, ToneWarm, ToneCool}, l.Tone)
	if l.Color == 0 {
		l.Tone = ToneNeutral // the tone is part of the colour grade
	}
	return l, ok
}

// OverlayKind is what is laid thinly over the picture.
type OverlayKind string

// Overlay kinds. OverlayNone is the zero Overlay: it is not stored.
const (
	OverlayNone      OverlayKind = "none"
	OverlayLightLeak OverlayKind = "light_leak"
	OverlayBokeh     OverlayKind = "bokeh"
	OverlaySparkle   OverlayKind = "sparkle"
)

// OverlayKinds lists every valid OverlayKind.
func OverlayKinds() []OverlayKind {
	return []OverlayKind{OverlayNone, OverlayLightLeak, OverlayBokeh, OverlaySparkle}
}

// DefaultOverlayIntensity is the strength of an Overlay that does not say.
const DefaultOverlayIntensity = 0.3

// Overlay is the light laid over the picture around the cut points and over the highlighted clips, under the texts.
// The zero value is none.
type Overlay struct {
	Kind      OverlayKind `json:"kind,omitempty"`
	Intensity float64     `json:"intensity,omitempty"`
}

// Normalize gives no overlay its one form and fills the default strength; false when it is not valid.
func (o Overlay) Normalize() (Overlay, bool) {
	if o.Kind == "" || o.Kind == OverlayNone {
		return Overlay{}, true
	}
	if o.Intensity == 0 {
		o.Intensity = DefaultOverlayIntensity
	}
	return o, slices.Contains(OverlayKinds(), o.Kind) && share(o.Intensity)
}

// Crop is the part of the source picture a clip uses, in shares of its width and height (it takes away black bars
// baked into a Take). The zero value is the whole picture.
type Crop struct {
	X float64 `json:"x,omitempty"`
	Y float64 `json:"y,omitempty"`
	W float64 `json:"w,omitempty"`
	H float64 `json:"h,omitempty"`
}

// MinCropShare is the smallest share of the width or height a Crop keeps.
const MinCropShare = 0.3

// Normalize gives the whole picture its one form; false when it is not valid.
func (c Crop) Normalize() (Crop, bool) {
	if c == (Crop{}) || c == (Crop{W: 1, H: 1}) {
		return Crop{}, true
	}
	ok := share(c.X) && share(c.Y) && share(c.W) && share(c.H) && c.W >= MinCropShare && c.H >= MinCropShare &&
		c.X+c.W <= 1+1e-9 && c.Y+c.H <= 1+1e-9
	return c, ok
}

// Measure is what was measured on the used part of the Take of a clip.
type Measure struct {
	// Motion is the mean change of the luma from frame to frame (signalstats YDIF, 0 to 255): about 0 is a still.
	Motion float64
	// Bars is the picture inside the black bars baked into the Take; zero when it has none.
	Bars Crop
}

// ClipManual says which effects of a clip the user set by hand: a Rough Cut that is made again keeps them.
type ClipManual struct {
	Motion     bool `json:"motion,omitempty"`
	Transition bool `json:"transition,omitempty"`
	// Cut covers the In and Out points: the sync to the sound leaves the clip as it is.
	Cut bool `json:"cut,omitempty"`
	// Texts covers the caption and the text elements with their animations.
	Texts bool `json:"texts,omitempty"`
	// Layout covers Crop, EndCard and Highlight.
	Layout bool `json:"layout,omitempty"`
	// EndCard says the user put the end card on the clip or took it off; a Layout of the crop alone does not.
	EndCard bool `json:"end_card,omitempty"`
}

// TimelineStyle is the effects of a whole Edit Timeline. The zero value renders as before styles existed.
type TimelineStyle struct {
	// Preset is the Style Preset the Rough Cut applied ("" for none).
	Preset  string  `json:"preset,omitempty"`
	Look    Look    `json:"look,omitzero"`
	Overlay Overlay `json:"overlay,omitzero"`
	// RichText draws the texts as images (rounded badges, outlines, shadows) instead of with drawtext.
	RichText bool `json:"rich_text,omitempty"`
	// CaptionAnimation is how the captions enter: "" (at once), "fade", "slide_up" or "pop".
	CaptionAnimation string `json:"caption_animation,omitempty"`
	// The Manual fields: the user set the effect by hand.
	ManualLook             bool `json:"manual_look,omitempty"`
	ManualOverlay          bool `json:"manual_overlay,omitempty"`
	ManualRichText         bool `json:"manual_rich_text,omitempty"`
	ManualCaptionAnimation bool `json:"manual_caption_animation,omitempty"`
}

// Normalize normalizes Look and Overlay; false when one is not valid.
func (s TimelineStyle) Normalize() (TimelineStyle, bool) {
	look, lok := s.Look.Normalize()
	overlay, ook := s.Overlay.Normalize()
	s.Look, s.Overlay = look, overlay
	if s.CaptionAnimation == "none" {
		s.CaptionAnimation = ""
	}
	return s, lok && ook && slices.Contains([]string{"", "fade", "slide_up", "pop"}, s.CaptionAnimation)
}
