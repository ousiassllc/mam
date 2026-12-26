// Package cutsync moves the cut points and the telop entrances of an Edit Timeline to the sound: to the narration
// first, then to the beats of the music. A cut point is moved by rolling it: the clip before gets as much longer as
// the clip after gets shorter (or the other way round), so that no other cut point and not the length of the video
// change. Clips the user fixed are left alone.
package cutsync

import (
	"cmp"
	"math"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/lipclip"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Span is a spoken line on the timeline: the seconds it starts and ends at. Of a narration line these are those of its
// speech; of a dialogue line those of its whole sound, which Lip Sync goes by.
type Span struct {
	Start, End float64
	Text       string
}

// The limits of the narration sync, in seconds.
const (
	// MaxNarrationShift is the farthest a cut point moves to the start of a narration line.
	MaxNarrationShift = 0.6
	// LongGap is the stretch without narration that gets a change of picture when it has none.
	LongGap = 2.5
	// MaxGapShift is the farthest a cut point moves into such a stretch.
	MaxGapShift = 1.5

	// onTime is how close a cut point has to be to count as being at its mark.
	onTime = 0.05
	// sameSecond is how far a cut point may be from where a sync put it and still be that cut point.
	sameSecond = 0.01
	// minClosingSeconds keeps the last clip, which holds the call to action, readable (editor.MinCTASeconds).
	minClosingSeconds = 1.5
	// gapEdge keeps the change added to a stretch without narration off its ends.
	gapEdge = 0.25
	// minTelopSeconds is how long a telop whose entrance is delayed still stays on screen.
	minTelopSeconds = 1.0
	// minMatchRunes is the shortest telop taken to be the words of a line.
	minMatchRunes = 3
)

// Result says what was moved. Held are the joints the narration has its say on, moved or not: the beats leave them.
type Result struct {
	Cuts, Telops int
	Held         []int
}

// editor works on one copy of a timeline.
type editor struct {
	tl       domain.EditTimeline
	fixed    []bool
	dialogue []Span
	locked   map[int]bool // the joints that are at their mark
	held     map[int]bool // the joints a narration line has taken, wherever the Takes let them go
}

func newEditor(tl domain.EditTimeline, fixed []bool, dialogue []Span) *editor {
	e := &editor{tl: clone(tl), fixed: fixed, dialogue: dialogue, locked: map[int]bool{}, held: map[int]bool{}}
	starts := e.tl.Starts()
	for i, c := range e.tl.Clips {
		// A cut point an earlier sync set to the sound stays: the lines are placed at the starts of the Scenes, so that
		// the next run would find their speech a little later again, and the music is made anew with other beats; it
		// would move on and on. An edit that shifted the cut point since makes it free again.
		e.locked[i] = c.SyncedAt > 0 && math.Abs(starts[i]-c.SyncedAt) < sameSecond
	}
	return e
}

// clone is tl with its own clips and text elements.
func clone(tl domain.EditTimeline) domain.EditTimeline {
	out := domain.EditTimeline{Clips: slices.Clone(tl.Clips), Style: tl.Style}
	for i := range out.Clips {
		out.Clips[i].Texts = slices.Clone(out.Clips[i].Texts)
	}
	return out
}

// overlaps are the lengths of the two transitions around joint i and of the one at it: rolling the joint keeps them,
// or the length of the video would change.
func (e *editor) overlaps(i int) [3]float64 {
	return [3]float64{e.tl.OverlapSeconds(i - 1), e.tl.OverlapSeconds(i), e.tl.OverlapSeconds(i + 1)}
}

func (e *editor) isFixed(i int) bool { return i < len(e.fixed) && e.fixed[i] }

// Narration moves cut points to the starts of the narration lines, makes the telops that write a line enter with
// it, and gives a long stretch without narration a change of picture: a telop that enters in it, or else a cut point
// moved into it. Without narration the timeline is returned as it is. No cut point is moved into a dialogue line.
func Narration(tl domain.EditTimeline, fixed []bool, narration, dialogue []Span) (domain.EditTimeline, Result) {
	if len(narration) == 0 {
		return tl, Result{}
	}
	e := newEditor(tl, fixed, dialogue)
	res := Result{Cuts: e.toStarts(narration)}
	res.Telops = e.telops(narration)
	gaps := e.fillGaps(narration)
	res.Cuts, res.Telops = res.Cuts+gaps.Cuts, res.Telops+gaps.Telops
	for i := 1; i < len(e.tl.Clips); i++ {
		if e.locked[i] || e.held[i] {
			res.Held = append(res.Held, i)
		}
	}
	return e.tl, res
}

// toStarts moves the nearest cut point to the start of each line, the closest pairs first.
func (e *editor) toStarts(narration []Span) int {
	type pair struct {
		joint, line int
		off         float64
	}
	starts := e.tl.Starts()
	var pairs []pair
	moved, taken := 0, map[int]bool{}
	for n, s := range narration {
		for i := 1; i < len(starts); i++ {
			off := s.Start - starts[i]
			if e.locked[i] && math.Abs(off) <= MaxNarrationShift+1e-9 {
				taken[n] = true // the line has its cut point
			}
			if math.Abs(off) <= MaxNarrationShift+1e-9 {
				pairs = append(pairs, pair{i, n, off})
			}
		}
	}
	slices.SortStableFunc(pairs, func(a, b pair) int { return cmp.Compare(math.Abs(a.off), math.Abs(b.off)) })
	for _, p := range pairs {
		if e.locked[p.joint] || e.held[p.joint] || taken[p.line] {
			continue
		}
		taken[p.line] = true
		e.held[p.joint] = true
		if math.Abs(p.off) < onTime {
			e.lock(p.joint)
			continue
		}
		if d := e.move(p.joint, p.off); d != 0 {
			moved++
			e.settle(p.joint, p.off-d)
		}
	}
	return moved
}

// lock keeps the cut point of joint i where the sound put it, in this run and the next ones.
func (e *editor) lock(i int) {
	e.locked[i] = true
	e.tl.Clips[i].SyncedAt = round3(e.tl.Starts()[i])
}

// settle records joint i, moved to short of its mark, when it got there: one the Takes could not bring to the mark is
// tried again by the next run.
func (e *editor) settle(i int, short float64) {
	if math.Abs(short) < onTime {
		e.lock(i)
	}
}

// spare is the material of its Take a clip does not use: before its In and after its Out (none after when the length
// of the Take is unknown).
func spare(c domain.EditClip) (head, tail float64) {
	if c.SourceSeconds > 0 {
		tail = max(c.SourceSeconds-c.Out, 0)
	}
	return c.In, tail
}

// floor is the shortest clip i may get: the shortest clip there is, and twice each transition around it, which would
// otherwise be shortened and change the length of the video. The closing clip is not cut under minClosingSeconds.
func (e *editor) floor(i int) float64 {
	floor := max(domain.MinClipSeconds, 2*e.tl.OverlapSeconds(i), 2*e.tl.OverlapSeconds(i+1))
	if i == len(e.tl.Clips)-1 {
		floor = max(floor, min(minClosingSeconds, e.tl.Clips[i].Length()))
	}
	return floor
}

// move rolls the cut point of joint i by up to d seconds and returns how far it went (0: not at all).
func (e *editor) move(i int, d float64) float64 {
	if i <= 0 || i >= len(e.tl.Clips) || e.isFixed(i-1) || e.isFixed(i) {
		return 0
	}
	prev, next := &e.tl.Clips[i-1], &e.tl.Clips[i]
	longer, shorter := prev, next // a later cut point: the clip before grows
	floor := e.floor(i)
	if d < 0 {
		longer, shorter, floor = next, prev, max(e.floor(i-1), readable(*prev))
	}
	head, tail := spare(*longer)
	by := min(math.Abs(d), head+tail, shorter.Length()-floor)
	by = math.Floor(by*1000+1e-6) / 1000
	if by < onTime {
		return 0
	}
	d = math.Copysign(by, d)
	if e.intoDialogue(e.tl.Starts()[i], d) {
		return 0
	}
	old, was, overlaps, lines := *prev, *next, e.overlaps(i), e.lineClips()
	old.Texts, was.Texts = slices.Clone(prev.Texts), slices.Clone(next.Texts)
	if d > 0 {
		after := min(by, tail)
		prev.Out = round3(prev.Out + after)
		prev.In = round3(prev.In - (by - after))
		next.In = round3(next.In + by)
	} else {
		before := min(by, head)
		next.In = round3(next.In - before)
		next.Out = round3(next.Out + (by - before))
		prev.Out = round3(prev.Out - by)
	}
	// The telops of the clip after keep their moments of the video; one at its start keeps entering with it.
	for j := range next.Texts {
		if t := &next.Texts[j]; t.Start > 0 {
			t.Start = round3(max(t.Start-d, 0))
		}
	}
	prev.Texts, next.Texts = textel.Fit(prev.Texts, prev.Length()), textel.Fit(next.Texts, next.Length())
	// A transition a short clip had cut down would grow back and shorten the video; and a transition makes the clips
	// overlap, so that a line near the cut point can fall to the other clip although the cut point stays clear of it.
	if e.overlaps(i) != overlaps || !slices.Equal(e.lineClips(), lines) {
		*prev, *next = old, was
		return 0
	}
	return d
}

// readable is the shortest the clip gets cut from its end with every text element that enters later still on screen
// for minTelopSeconds (or as long as it is now).
func readable(c domain.EditClip) float64 {
	floor := 0.0
	for _, t := range c.Texts {
		if t.Start > 0 {
			floor = max(floor, t.Start+min(minTelopSeconds, c.Length()-t.Start))
		}
	}
	return floor
}

// intoDialogue reports whether moving a cut point from second at by d takes it into or over a dialogue line: the line
// would run over the cut, or fall to the other clip.
func (e *editor) intoDialogue(at, d float64) bool {
	from, to := min(at, at+d), max(at, at+d)
	return slices.ContainsFunc(e.dialogue, func(s Span) bool {
		first, last := s.Start+onTime, s.End-onTime
		inside := at > first && at < last
		return !inside && to > first && from < last
	})
}

// lineClip is what Lip Sync makes of a dialogue line: the clip it gives it to and whether the line runs over its end.
type lineClip struct {
	clip    int
	crosses bool
}

func (e *editor) lineClips() []lineClip {
	starts := e.tl.Starts()
	span := func(i int) (float64, float64) { return starts[i], e.tl.Clips[i].Length() }
	out := make([]lineClip, len(e.dialogue))
	for n, s := range e.dialogue {
		out[n].clip, out[n].crosses = lipclip.Of(len(starts), span, s.Start, s.End)
	}
	return out
}

// clipAt is the clip that is on screen at second at: the last one that has started.
func (e *editor) clipAt(at float64) (index int, start float64) {
	for i, s := range e.tl.Starts() {
		if s <= at+1e-9 {
			index, start = i, s
		}
	}
	return index, start
}

// enter makes element j of clip i enter at second at of the clip. One with a Duration leaves when it did before, or
// after minTelopSeconds.
func (e *editor) enter(i, j int, at float64) {
	t := &e.tl.Clips[i].Texts[j]
	end := t.Start + t.Duration
	t.Start = round3(at)
	if t.Duration > 0 {
		t.Duration = round3(min(max(end-t.Start, minTelopSeconds), e.tl.Clips[i].Length()-t.Start))
	}
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
