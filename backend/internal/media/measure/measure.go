// Package measure measures the picture of a Take for the Editor Judge: how much it moves and the black bars baked into it.
package measure

import (
	"bufio"
	"bytes"
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
)

const (
	// side is the size cropdetect looks at, so that what it finds is a share of the picture whatever the size or rotation.
	side = 1000
	// blackLimit is the brightest a line of a bar is (8 bit luma; black is 16 in limited range): a dim scene is above it.
	blackLimit = 20
	// minBar is the thinnest bar that counts, maxSkew how much the two bars of a pair may differ and minPicture the
	// smallest picture between them (16:9 in 9:16 keeps 0.32), all as shares of the width or height.
	minBar     = 0.02
	maxSkew    = 0.015
	minPicture = 0.3
	// inset takes the blurred edge of a bar away with it.
	inset = 0.002
)

// Range measures the picture of path from start to end seconds. The second result is false when it cannot be measured
// (no ffmpeg, an unreadable file, fewer than two frames). A range of a file that was measured before is not read again.
func Range(ctx context.Context, tools *media.Tools, path string, start, end float64) (editfx.Measure, bool) {
	if !tools.Available() || end <= start {
		return editfx.Measure{}, false
	}
	k, ok := cacheKey(tools.FFmpegPath(), path, start, end)
	if !ok {
		return editfx.Measure{}, false
	}
	if m, ok := cached(k); ok {
		return m, true
	}
	n := strconv.Itoa(side)
	out, err := tools.Analyze(ctx, path, start, end-start, "format=yuv420p,signalstats,scale="+n+":"+n+":flags=neighbor,"+
		"cropdetect=limit="+strconv.Itoa(blackLimit)+":round=2:reset=0,metadata=print:file=-")
	if err != nil {
		return editfx.Measure{}, false
	}
	m, ok := parse(out)
	if ok {
		remember(k, m)
	}
	return m, ok
}

// parse reads what metadata=print wrote: the mean YDIF of the frames after the first (which has nothing before it), and
// the area cropdetect saw something in over the whole range (its last answer: it only grows).
func parse(out []byte) (editfx.Measure, bool) {
	sum, frames := 0.0, 0
	area := map[string]float64{}
	lines := bufio.NewScanner(bytes.NewReader(out))
	for lines.Scan() {
		key, value, ok := strings.Cut(lines.Text(), "=")
		if !ok {
			continue
		}
		v, err := strconv.ParseFloat(value, 64)
		if err != nil {
			continue
		}
		switch key {
		case "lavfi.signalstats.YDIF":
			sum, frames = sum+v, frames+1
		case "lavfi.cropdetect.x", "lavfi.cropdetect.y", "lavfi.cropdetect.w", "lavfi.cropdetect.h":
			area[key[len("lavfi.cropdetect."):]] = v / side
		}
	}
	if frames < 2 {
		return editfx.Measure{}, false
	}
	return editfx.Measure{Motion: sum / float64(frames-1), Bars: bars(area["x"], area["y"], area["w"], area["h"])}, true
}

// bars is the picture inside the black bars, zero when there are none. Bars come as a pair of like width on two opposite
// sides of a picture that runs the whole of the other axis (a letterbox or a pillarbox): a dark scene with something lit in
// it is dark on all sides or lopsided, and one that is black all over has no area.
func bars(x, y, w, h float64) editfx.Crop {
	pair := func(at, size float64) bool {
		before, after := at, 1-at-size
		return size >= minPicture && before >= minBar && after >= minBar && math.Abs(before-after) <= maxSkew
	}
	whole := func(size float64) bool { return size > 1-minBar }
	switch {
	case pair(y, h) && whole(w):
		return editfx.Crop{W: 1, Y: y + inset, H: h - 2*inset}
	case pair(x, w) && whole(h):
		return editfx.Crop{X: x + inset, W: w - 2*inset, H: 1}
	}
	return editfx.Crop{}
}
