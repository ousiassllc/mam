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
	// musicEdge keeps the cut points where one piece of music takes over from another out of it.
	musicEdge = 0.25
)

// Music is one piece of music on the timeline: where it plays and the seconds of its beats.
type Music struct {
	Start, End float64
	Beats      []float64
}

// Beats moves the cut points under a piece of music to its nearest beat. A cut point at the start of a narration
// line stays there: the narration comes before the beat. No cut point is moved into a dialogue line. A cut point
// that is on a beat now is marked Synced: the music of the next run does not move it again. It returns the number of
// cut points moved.
func Beats(tl domain.EditTimeline, fixed []bool, music []Music, narration, dialogue []Span) (domain.EditTimeline, int) {
	if len(music) == 0 {
		return tl, 0
	}
	e := newEditor(tl, fixed, dialogue)
	moved := 0
	for i := 1; i < len(e.tl.Clips); i++ {
		at := e.tl.Starts()[i]
		if e.locked[i] || slices.ContainsFunc(narration, func(s Span) bool { return math.Abs(s.Start-at) < 2*onTime }) {
			continue
		}
		for _, m := range music {
			inside := func(v float64) bool { return v > m.Start+musicEdge && v < m.End-musicEdge }
			if !inside(at) || len(m.Beats) == 0 {
				continue
			}
			beat := slices.MinFunc(m.Beats, func(a, b float64) int {
				if math.Abs(a-at) < math.Abs(b-at) {
					return -1
				}
				return 1
			})
			switch off := beat - at; {
			case !inside(beat) || math.Abs(off) > MaxBeatShift:
			case math.Abs(off) <= onBeat:
				e.lock(i)
			case e.move(i, off) != 0:
				e.lock(i)
				moved++
			}
			break
		}
	}
	return e.tl, moved
}
