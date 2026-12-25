package overlay

import (
	"fmt"
	"math"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// popSteps are the sizes a popping text takes over its entrance, each until that share of it; its own size follows.
var popSteps = []struct{ until, scale float64 }{
	{0.25, textel.PopStartScale}, {0.5, 0.98}, {0.75, textel.PopPeakScale}, {1, 1.02},
}

// motion is one drawing of a text over a part of the cut.
type motion struct {
	size int
	// done goes from 0 to 1 over a fade or slide_up entrance, which takes seconds from start ("" without one).
	done           string
	start, seconds float64
	// window is the enable option of the time the text is shown ("" for the whole cut).
	window string
}

// drop is what is added to the y of the text: a slide_up starts slide pixels low, easing out (fast at first,
// settling at the end). "" when it does not slide.
func (m motion) drop(slide int) string {
	if slide == 0 || m.done == "" {
		return ""
	}
	return fmt.Sprintf("+%d*pow(1-%s,2)", slide, m.done)
}

// options are the drawtext options of the entrance and the time it is shown.
func (m motion) options() string {
	if m.done == "" {
		return m.window
	}
	return fmt.Sprintf(":alpha='%s'", m.done) + m.window
}

// animate is the drawings of a text of the given font size over its time. Every one has a constant size: ffmpeg 8.0.1
// crashes (segmentation fault) on a fontsize expression, so a pop is several drawings shown one after another.
func animate(e textel.Element, size int) []motion {
	// shownShare is the most of a text's time its entrance takes: the last frames show it whole.
	const shownShare = 0.8
	m := motion{size: size, start: e.Start, seconds: e.AnimationSeconds}
	if m.seconds == 0 {
		m.seconds = textel.DefaultAnimationSeconds
	}
	if shown := e.Duration; shown > 0 {
		m.seconds = min(m.seconds, shown*shownShare) // a text shown for less than its entrance still appears whole
	}
	switch e.Animation {
	case textel.AnimationFade, textel.AnimationSlideUp:
		// t is the time of the cut.
		m.done = fmt.Sprintf("min(1,max(0,(t-%.3f)/%.3f))", e.Start, m.seconds)
	case textel.AnimationPop:
		return pop(e, m)
	}
	m.window = enableWhile(e)
	return []motion{m}
}

// pop is popSteps over the entrance, then the text settled for the rest of the time of e.
func pop(e textel.Element, settled motion) []motion {
	out := make([]motion, 0, len(popSteps)+1)
	from := e.Start
	for _, s := range popSteps {
		to := e.Start + s.until*settled.seconds
		step := settled
		step.size = int(math.Round(float64(settled.size) * s.scale))
		step.window = fmt.Sprintf(":enable='gte(t,%.3f)*lt(t,%.3f)'", from, to)
		out, from = append(out, step), to
	}
	if e.Duration > 0 {
		// The entrance takes less than the Duration (shownShare), so there is time left.
		settled.window = fmt.Sprintf(":enable='gte(t,%.3f)*lt(t,%.3f)'", from, e.Start+e.Duration)
	} else {
		settled.window = fmt.Sprintf(":enable='gte(t,%.3f)'", from)
	}
	return append(out, settled)
}

// enableWhile limits the filter to the time of the element ("" for the whole cut).
func enableWhile(e textel.Element) string {
	switch {
	case e.Duration > 0:
		return fmt.Sprintf(":enable='gte(t,%.3f)*lt(t,%.3f)'", e.Start, e.Start+e.Duration)
	case e.Start > 0:
		return fmt.Sprintf(":enable='gte(t,%.3f)'", e.Start)
	}
	return ""
}
