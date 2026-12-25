// Package editfx is the effects a clip of the Edit Timeline can carry: the transition into it and
// the camera move of its picture. It depends on nothing.
package editfx

import (
	"math"
	"slices"
)

// TransitionType is how a clip of the Edit Timeline follows the one before it (F-18 Simple).
type TransitionType string

// Transition types. Cut is a hard cut; the others overlap the two clips.
const (
	TransitionCut         TransitionType = "cut"
	TransitionFade        TransitionType = "fade"
	TransitionFadeBlack   TransitionType = "fade_black"
	TransitionDissolve    TransitionType = "dissolve"
	TransitionSlideLeft   TransitionType = "slide_left"
	TransitionSlideRight  TransitionType = "slide_right"
	TransitionSlideUp     TransitionType = "slide_up"
	TransitionSmoothLeft  TransitionType = "smooth_left"
	TransitionSmoothRight TransitionType = "smooth_right"
	TransitionFadeWhite   TransitionType = "fade_white"
	TransitionZoomIn      TransitionType = "zoom_in"
	TransitionHBlur       TransitionType = "hblur"
	TransitionCoverLeft   TransitionType = "cover_left"
)

// transitions lists every TransitionType with the ffmpeg xfade transition that makes it ("cut" joins
// without one). zoomin needs ffmpeg 5.0 or later and coverleft 6.1 or later.
var transitions = []struct {
	t     TransitionType
	xfade string
}{
	{TransitionCut, "cut"}, {TransitionFade, "fade"}, {TransitionFadeBlack, "fadeblack"}, {TransitionDissolve, "dissolve"},
	{TransitionSlideLeft, "slideleft"}, {TransitionSlideRight, "slideright"}, {TransitionSlideUp, "slideup"},
	{TransitionSmoothLeft, "smoothleft"}, {TransitionSmoothRight, "smoothright"}, {TransitionFadeWhite, "fadewhite"},
	{TransitionZoomIn, "zoomin"}, {TransitionHBlur, "hblur"}, {TransitionCoverLeft, "coverleft"},
}

// TransitionTypes lists every valid TransitionType.
func TransitionTypes() []TransitionType {
	out := make([]TransitionType, len(transitions))
	for i, v := range transitions {
		out[i] = v.t
	}
	return out
}

// XFade is the name ffmpeg has for t ("cut" for a hard cut), "" for an unknown type.
func (t TransitionType) XFade() string {
	for _, v := range transitions {
		if v.t == t {
			return v.xfade
		}
	}
	return ""
}

// Valid reports whether t is a known transition.
func (t TransitionType) Valid() bool { return t.XFade() != "" }

// MotionType is the slow camera move put on the picture of a clip. The texts drawn over the clip do not move.
type MotionType string

// Motion types. MotionNone is the zero Motion: it is not stored.
const (
	MotionNone     MotionType = "none"
	MotionPushIn   MotionType = "push_in"
	MotionPullOut  MotionType = "pull_out"
	MotionPanLeft  MotionType = "pan_left"
	MotionPanRight MotionType = "pan_right"
)

// MotionTypes lists every valid MotionType.
func MotionTypes() []MotionType {
	return []MotionType{MotionNone, MotionPushIn, MotionPullOut, MotionPanLeft, MotionPanRight}
}

// MotionEasing is how the move speeds up and slows down.
type MotionEasing string

// Motion easings: smooth (smoothstep: slow at both ends, the default) and linear.
const (
	EasingSmooth MotionEasing = "smooth"
	EasingLinear MotionEasing = "linear"
)

// MotionEasings lists every valid MotionEasing.
func MotionEasings() []MotionEasing { return []MotionEasing{EasingSmooth, EasingLinear} }

// Limits of the amount of a Motion: the share the picture is enlarged by.
const (
	DefaultMotionAmount = 0.1
	MaxMotionAmount     = 0.3
)

// Motion is the camera move of a clip over its whole length. The zero value is no move.
type Motion struct {
	Type MotionType `json:"type"`
	// Amount is how far the picture is enlarged (0.1 is 10 %): a push in ends and a pull out starts
	// there, a pan stays there.
	Amount float64      `json:"amount,omitempty"`
	Easing MotionEasing `json:"easing,omitempty"`
}

// Normalize gives no move its one form (the zero Motion) and fills the defaults of a move; false when it is not valid.
func (m Motion) Normalize() (Motion, bool) {
	if m.Type == "" || m.Type == MotionNone {
		return Motion{}, true
	}
	if m.Amount == 0 {
		m.Amount = DefaultMotionAmount
	}
	if m.Easing == "" {
		m.Easing = EasingSmooth
	}
	ok := slices.Contains(MotionTypes(), m.Type) && slices.Contains(MotionEasings(), m.Easing) &&
		!math.IsNaN(m.Amount) && m.Amount > 0 && m.Amount <= MaxMotionAmount
	return m, ok
}
