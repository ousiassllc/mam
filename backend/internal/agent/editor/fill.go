package editor

import "github.com/ousiassllc/mam/backend/internal/domain"

// fill makes a cut that the overlaps of its transitions left shorter than want seconds that long
// again: clips run on as far as their Takes reach (the last ones first, so that the opening stays
// as short as it was), and a transition that cannot be made up for becomes a hard cut. The clip at i
// is not lengthened when keepLength(i), and keeps its transition when keepTransition(i) (nil: no
// clip). It changes tl in place.
func fill(tl domain.EditTimeline, want float64, keepLength, keepTransition func(i int) bool) {
	short := func() float64 { return want - tl.Duration() }
	free := func(keep func(int) bool, i int) bool { return keep == nil || !keep(i) }
	for i := len(tl.Clips) - 1; i >= 0 && short() > 0.001; i-- {
		if c := &tl.Clips[i]; free(keepLength, i) && c.SourceSeconds > c.Out {
			c.Out = round3(c.Out + min(short(), c.SourceSeconds-c.Out))
		}
	}
	for i := len(tl.Clips) - 1; i > 0 && short() > 0.001; i-- {
		if c := &tl.Clips[i]; free(keepTransition, i) && tl.OverlapSeconds(i) > 0 {
			c.Transition = domain.Transition{Type: domain.TransitionCut}
		}
	}
}
