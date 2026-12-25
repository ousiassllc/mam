package overlay

import (
	"fmt"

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

// motion is how a line of a block is drawn over time: the values of fontsize and y (the baseline minus the ascent) and
// the options added for the entrance. A block without animation gets constants and no option.
type motion struct{ size, y, options string }

func animate(b textel.Block, baseline int) motion {
	m := motion{size: fmt.Sprint(b.Size), y: fmt.Sprintf("%d-ascent", baseline)}
	seconds := b.Element.AnimationSeconds
	if seconds == 0 {
		seconds = textel.DefaultAnimationSeconds
	}
	if shown := b.Element.Duration; shown > 0 {
		seconds = min(seconds, shown) // a text shown for less than its entrance still appears whole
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
		// Grows to the peak in the first 60 % of the entrance, then settles.
		const peakAt = 0.6
		m.size = fmt.Sprintf("'%d*if(lt(%s,%.1f),%.2f+%.3f*%s,%.2f-%.3f*(%s-%.1f))'", b.Size,
			done, peakAt, textel.PopStartScale, (textel.PopPeakScale-textel.PopStartScale)/peakAt, done,
			textel.PopPeakScale, (textel.PopPeakScale-1)/(1-peakAt), done, peakAt)
	}
	return m
}
