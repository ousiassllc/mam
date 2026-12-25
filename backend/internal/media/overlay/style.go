package overlay

import (
	"fmt"
	"math"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// textStyle is the look of the caption and of body texts.
const textStyle = "fontcolor=white:borderw=2:bordercolor=black@0.8:box=1:boxcolor=black@0.4"

// roleStyle is the look of a text element (textel gives the size of its font and of the margin of its box): a PR mark
// is a faint label, a product name large lettering without a box, a price a red badge and a call to action a yellow
// button.
func roleStyle(role textel.Role, size int) string {
	switch role {
	case textel.RolePR:
		return "fontcolor=white@0.85:box=1:boxcolor=black@0.35"
	case textel.RoleProductName:
		shadow := max(size/20, 1)
		return fmt.Sprintf("fontcolor=white:borderw=%d:bordercolor=black@0.85:shadowcolor=black@0.6:shadowx=%d:shadowy=%d",
			max(size/24, 2), shadow, shadow)
	case textel.RolePrice:
		return "fontcolor=white:box=1:boxcolor=0xD7263D"
	case textel.RoleCTA:
		return "fontcolor=0x111111:box=1:boxcolor=0xFFC400"
	}
	return textStyle
}

// motion is one drawtext of a line of a block: its font size, the value of y (the baseline minus the ascent) and the
// options added for the entrance and the time it is shown.
type motion struct {
	size       int
	y, options string
}

// popSteps are the sizes a popping text takes over its entrance, each until that share of it; its own size follows.
var popSteps = []struct{ until, scale float64 }{
	{0.25, textel.PopStartScale}, {0.5, 0.98}, {0.75, textel.PopPeakScale}, {1, 1.02},
}

// animate is the drawtext filters that draw one line of a block over its time. Every one has a constant font size:
// ffmpeg 8.0.1 crashes (segmentation fault) on a fontsize expression, so a pop is several filters shown one after
// another.
func animate(b textel.Block, baseline int) []motion {
	// shownShare is the most of a text's time its entrance takes: the last frames show it whole.
	const shownShare = 0.8
	m := motion{size: b.Size, y: fmt.Sprintf("%d-ascent", baseline)}
	seconds := b.Element.AnimationSeconds
	if seconds == 0 {
		seconds = textel.DefaultAnimationSeconds
	}
	if shown := b.Element.Duration; shown > 0 {
		seconds = min(seconds, shown*shownShare) // a text shown for less than its entrance still appears whole
	}
	// done goes from 0 to 1 over the entrance. t is the time of the cut.
	done := fmt.Sprintf("min(1,max(0,(t-%.3f)/%.3f))", b.Element.Start, seconds)
	switch b.Element.Animation {
	case textel.AnimationFade:
		m.options = fmt.Sprintf(":alpha='%s'", done)
	case textel.AnimationSlideUp:
		// Easing out: fast at first, settling at the end.
		m.y = fmt.Sprintf("'%d+%d*pow(1-%s,2)-ascent'", baseline, b.Slide, done)
		m.options = fmt.Sprintf(":alpha='%s'", done)
	case textel.AnimationPop:
		return pop(b.Element, m, seconds)
	}
	m.options += enableWhile(b.Element)
	return []motion{m}
}

// pop is the filters of a popping line: popSteps over the entrance of seconds, then settled for the rest of the time of e.
func pop(e textel.Element, settled motion, seconds float64) []motion {
	out := make([]motion, 0, len(popSteps)+1)
	from := e.Start
	for _, s := range popSteps {
		to := e.Start + s.until*seconds
		step := settled
		step.size = int(math.Round(float64(settled.size) * s.scale))
		step.options = fmt.Sprintf(":enable='gte(t,%.3f)*lt(t,%.3f)'", from, to)
		out, from = append(out, step), to
	}
	end := e.Start + e.Duration
	switch {
	case e.Duration == 0:
		settled.options = fmt.Sprintf(":enable='gte(t,%.3f)'", from)
	case from < end-1e-9:
		settled.options = fmt.Sprintf(":enable='gte(t,%.3f)*lt(t,%.3f)'", from, end)
	default:
		return out // shown only for its entrance
	}
	return append(out, settled)
}
