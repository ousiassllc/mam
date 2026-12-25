package textel

import "math"

// Animation is how a text element enters the picture.
type Animation string

// Animations of a text element.
const (
	// AnimationNone shows the text at once. Normalize writes it as the empty value.
	AnimationNone    Animation = "none"
	AnimationFade    Animation = "fade"
	AnimationSlideUp Animation = "slide_up"
	AnimationPop     Animation = "pop"
)

// Animations lists every valid Animation.
func Animations() []Animation {
	return []Animation{AnimationNone, AnimationFade, AnimationSlideUp, AnimationPop}
}

const (
	// DefaultAnimationSeconds is how long an entrance takes when the element does not say.
	DefaultAnimationSeconds = 0.3
	// MaxAnimationSeconds is the longest entrance.
	MaxAnimationSeconds = 1.0

	// PopStartScale and PopPeakScale are the sizes, in font sizes, a popping text starts from and overshoots to.
	PopStartScale = 0.9
	// PopPeakScale is the overshoot the layout keeps room for.
	PopPeakScale = 1.05

	// slideDivisor gives the way a text slides up as a share of the shorter side (30 px of 1080).
	slideDivisor = 36
)

// room is the space in pixels an entrance needs above and below the final place of a block of the given font size on a
// picture of shorter side short, and how far the text slides.
func (a Animation) room(size, short int) (above, below, slide int) {
	switch a {
	case AnimationSlideUp:
		slide = short / slideDivisor
		return 0, slide, slide
	case AnimationPop:
		grow := int(math.Ceil(float64(size) * (PopPeakScale - 1)))
		return grow, grow, 0
	}
	return 0, 0, 0
}
