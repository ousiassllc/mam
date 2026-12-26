package cutsync

import (
	"math"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// The limits of the beat sync, in seconds.
const (
	// MaxBeatShift is the farthest a cut point moves to a beat: half the beat of 100 BPM.
	MaxBeatShift = 0.3
	// onBeat is how close to a beat counts as on it: about a frame.
	onBeat = 0.03
)

// Music is one piece of music on the timeline: where it plays and the seconds of its beats.
type Music struct {
	Start, End float64
	Beats      []float64
}

// Beats moves the cut points under a piece of music to its nearest beat. A cut point at the start of a narration
// line stays there, as do the joints held by the narration sync: the narration comes before the beat. No cut point is moved into a dialogue line. A cut point
// that is on a beat now is marked (SyncedAt): the music of the next run does not move it again. It returns the number of
// cut points moved.
func Beats(tl domain.EditTimeline, fixed []bool, music []Music, narration, dialogue []Span, held ...int) (domain.EditTimeline, int) {
	if len(music) == 0 {
		return tl, 0
	}
	e := newEditor(tl, fixed, dialogue)
	moved := 0
	for i := 1; i < len(e.tl.Clips); i++ {
		at := e.tl.Starts()[i]
		if e.locked[i] || slices.Contains(held, i) || slices.ContainsFunc(narration, func(s Span) bool { return math.Abs(s.Start-at) < 2*onTime }) {
			continue
		}
		beat, ok := nearestBeat(music, at)
		if !ok {
			continue
		}
		switch off := beat - at; {
		case math.Abs(off) <= onBeat:
			e.lock(i)
		default:
			if d := e.move(i, off); d != 0 {
				e.settle(i, off-d)
				moved++
			}
		}
	}
	return e.tl, moved
}

// nearestBeat is the beat closest to second at, no farther than MaxBeatShift. A beat counts where its piece plays:
// the cut point where one piece takes over from another takes a beat of either.
func nearestBeat(music []Music, at float64) (beat float64, ok bool) {
	for _, m := range music {
		for _, b := range m.Beats {
			if b >= m.Start && b <= m.End && math.Abs(b-at) <= MaxBeatShift && (!ok || math.Abs(b-at) < math.Abs(beat-at)) {
				beat, ok = b, true
			}
		}
	}
	return beat, ok
}
