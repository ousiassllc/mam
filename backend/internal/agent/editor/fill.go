package editor

import "github.com/ousiassllc/mam/backend/internal/domain"

// fill makes a cut that the overlaps of its transitions left shorter than want seconds that long
// again: clips run on as far as their Takes reach (the last ones first, so that the opening stays
// as short as it was), and a transition that cannot be made up for becomes a hard cut. Clips for
// which fixed is true are not lengthened and keep their transition. It changes tl in place.
func fill(tl domain.EditTimeline, want float64, fixed func(domain.EditClip) bool) {
	short := func() float64 { return want - tl.Duration() }
	free := func(c domain.EditClip) bool { return fixed == nil || !fixed(c) }
	for i := len(tl.Clips) - 1; i >= 0 && short() > 0.001; i-- {
		if c := &tl.Clips[i]; free(*c) && c.SourceSeconds > c.Out {
			c.Out = round3(c.Out + min(short(), c.SourceSeconds-c.Out))
		}
	}
	for i := len(tl.Clips) - 1; i > 0 && short() > 0.001; i-- {
		if c := &tl.Clips[i]; free(*c) && tl.OverlapSeconds(i) > 0 {
			c.Transition = domain.Transition{Type: domain.TransitionCut}
		}
	}
}
