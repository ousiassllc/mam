package cutsync

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// telops moves the entrance of the telops to the lines: one that writes a line said while its clip is on screen
// enters with the line, and one that enters close to a line enters with it. The PR mark stays where it is.
func (e *editor) telops(narration []Span) int {
	moved := 0
	starts := e.tl.Starts()
	for i, c := range e.tl.Clips {
		if e.isFixed(i) {
			continue
		}
		for j, t := range c.Texts {
			// A telop that enters with a cut point an earlier sync set stays with it (see newEditor).
			if t.Role == textel.RolePR || (t.Start == 0 && e.locked[i]) {
				continue
			}
			best, off := -1.0, math.Inf(1)
			for _, s := range narration {
				local := s.Start - starts[i]
				if local < -onTime || local > c.Length()-minTelopSeconds {
					continue
				}
				near := math.Abs(local - t.Start)
				if writes(t.Text, s.Text) || (t.Start > 0 && near <= MaxNarrationShift+1e-9) {
					if near < off {
						best, off = max(local, 0), near
					}
				}
			}
			if best >= 0 && off > onTime {
				e.enter(i, j, best)
				moved++
			}
		}
	}
	return moved
}

// plain is s without the spaces and punctuation that a telop and a spoken line write differently.
func plain(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || unicode.IsPunct(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
}

// writes reports whether the telop is words of the line.
func writes(telop, line string) bool {
	t := plain(telop)
	return len([]rune(t)) >= minMatchRunes && strings.Contains(plain(line), t)
}

// fillGaps gives each long stretch without narration that has no change of picture one: a telop that entered at
// the start of its clip enters in the middle of the stretch, or else the closest cut point moves into it.
func (e *editor) fillGaps(narration []Span) Result {
	lines := slices.Clone(narration)
	slices.SortFunc(lines, func(a, b Span) int { return cmp.Compare(a.Start, b.Start) })
	lines = append(lines, Span{Start: e.tl.Duration()})
	var res Result
	end := 0.0
	for _, next := range lines {
		from, to := end, next.Start
		end = max(end, next.End)
		if to-from < LongGap || e.changes(from+gapEdge, to-gapEdge) {
			continue
		}
		middle := (from + to) / 2
		if e.lateTelop(middle) {
			res.Telops++
			continue
		}
		starts := e.tl.Starts()
		joint := -1
		for i := 1; i < len(starts); i++ {
			if !e.locked[i] && !e.held[i] && (joint < 0 || math.Abs(starts[i]-middle) < math.Abs(starts[joint]-middle)) {
				joint = i
			}
		}
		if joint < 0 || math.Abs(middle-starts[joint]) > MaxGapShift {
			continue
		}
		before := e.tl
		e.tl = clone(before)
		if d := e.move(joint, middle-starts[joint]); d != 0 && starts[joint]+d > from+gapEdge && starts[joint]+d < to-gapEdge {
			e.lock(joint)
			res.Cuts++
		} else {
			e.tl = before // a move that does not reach the stretch changes nothing to see in it
		}
	}
	return res
}

// changes reports whether the picture changes between from and to: a cut point, or a telop that enters.
func (e *editor) changes(from, to float64) bool {
	for i, start := range e.tl.Starts() {
		if i > 0 && start > from && start < to {
			return true
		}
		for _, t := range e.tl.Clips[i].Texts {
			if at := start + t.Start; t.Start > 0 && at > from && at < to {
				return true
			}
		}
	}
	return false
}

// lateTelop delays a telop of the clip on screen at second at to it, the price and the call to action first.
func (e *editor) lateTelop(at float64) bool {
	i, start := e.clipAt(at)
	c := e.tl.Clips[i]
	local := at - start
	if e.isFixed(i) || local < gapEdge || c.Length()-local < minTelopSeconds {
		return false
	}
	for _, role := range []textel.Role{textel.RolePrice, textel.RoleCTA, textel.RoleProductName, textel.RoleBody} {
		for j, t := range c.Texts {
			if t.Role == role && t.Start == 0 && (t.Duration == 0 || t.Duration >= local+minTelopSeconds) {
				e.enter(i, j, local)
				return true
			}
		}
	}
	return false
}
