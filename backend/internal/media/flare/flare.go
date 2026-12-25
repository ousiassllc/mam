// Package flare writes the ffmpeg filters that lay light (a light leak, bokeh, sparkles) thinly over a cut.
package flare

import (
	"fmt"
	"math"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media/graphfile"
)

// Spec is the light over one cut.
type Spec struct {
	Overlay editfx.Overlay
	// Head and Tail: a cut point precedes / follows the cut. Whole: the light covers all of the cut.
	Head, Tail, Whole bool
}

const (
	// window is how long the light at a cut point lasts; a short cut gives each end at most half of itself.
	window = 0.6
	// drift is the share of the frame's width the light travels in a second.
	drift = 0.02
)

// Filters is the part of a filter chain (with a leading comma) that lays s over cut i of seconds at fps on a w x h
// picture, "" for no light. Files the filters read are written to dir.
func Filters(dir string, i int, s Spec, w, h int, fps, seconds float64) (string, error) {
	kind := s.Overlay.Kind
	if kind == "" || kind == editfx.OverlayNone || s.Overlay.Intensity <= 0 || (!s.Head && !s.Tail && !s.Whole) {
		return "", nil
	}
	if fps <= 0 || seconds <= 0 {
		return "", fmt.Errorf("overlay: no frame rate or length for cut %d", i+1)
	}
	file, err := image(dir, kind, w, h)
	if err != nil {
		return "", fmt.Errorf("overlay: %w", err)
	}
	source := fmt.Sprintf("movie=filename=%s,format=rgba,colorchannelmixer=aa=%.4f", graphfile.QuotedPath(file), min(s.Overlay.Intensity, 1))
	step := float64(w) * drift

	var out strings.Builder
	// lay puts the light of one window over the picture: from start, faded by fade, drifting by speed pixels a second.
	// The light is margin pixels wider than the picture on each side, the most it travels, so that no edge shows.
	lay := func(n int, start float64, margin int, fade string, speed float64) {
		// The range is named: ffmpeg 8 would otherwise turn the whole picture full range to match the RGB image.
		fmt.Fprintf(&out, "[flm%d_%d];%s,scale=%d:%d:out_range=tv,format=yuva420p%s[fls%d_%d];[flm%d_%d][fls%d_%d]overlay=x='%d+%.2f*(t-%.3f)':y=0:eof_action=%s",
			i, n, source, w+2*margin, h, fade, i, n, i, n, i, n, -margin, speed, start, eofAction(s.Whole))
	}
	out.WriteString(",null")
	if s.Whole {
		// A still image, which overlay repeats to the end; centred on the middle of the cut.
		lay(0, seconds/2, int(math.Ceil(step*seconds/2)), "", step)
		return out.String(), nil
	}
	length := min(window, seconds/2)
	frames := max(int(math.Round(length*fps)), 2)
	length = float64(frames) / fps
	margin := int(math.Ceil(step * length))
	// frames of the still image from start, their opacity going in or out.
	moving := func(start float64, direction string) string {
		return fmt.Sprintf(",loop=loop=%d:size=1:start=0,settb=AVTB,setpts=(N/%.6f+%.6f)/TB,fade=t=%s:st=%.6f:d=%.6f:alpha=1",
			frames-1, fps, start, direction, start, length-1/fps)
	}
	if s.Head {
		lay(0, 0, margin, moving(0, "out"), step)
	}
	if s.Tail {
		// Start on a frame of the picture, so that the last image lands on its last frame.
		start := float64(max(int(math.Round(seconds*fps))-frames, 0)) / fps
		lay(1, start, margin, moving(start, "in"), -step)
	}
	return out.String(), nil
}

// eofAction keeps the still image of the whole cut, and takes a window's light away when it is over.
func eofAction(whole bool) string {
	if whole {
		return "repeat"
	}
	return "pass"
}
