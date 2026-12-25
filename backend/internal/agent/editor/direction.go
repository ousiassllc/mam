package editor

import (
	"fmt"
	"math"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// MinCoveredTransitionSeconds is the shortest transition a Rough Cut keeps: when the Takes have less
// spare material than this at a joint, the joint is a hard cut.
const MinCoveredTransitionSeconds = 0.1

// CoverTransitions keeps the transitions of a Rough Cut from making it shorter than its clips
// (a transition overlaps the two clips it joins). The overlap is made up with the material the Takes
// have to spare: the clip before runs on past its Out, then the clip itself starts before its In,
// then it runs on past its own Out. A joint the Takes cannot cover gets a transition as long as they
// can, or a hard cut below MinCoveredTransitionSeconds. A Take of unknown length has no spare end.
// The In and Out of a Shot whose Editing is fixed are not changed. kept names the Shots whose clip
// is the user's own, brought back from the version before: the transition into it stays too (a note
// says when the Takes do not cover it). The notes say which transitions were shortened or removed.
func CoverTransitions(tl domain.EditTimeline, shots map[string]ShotFacts, kept map[string]bool) (domain.EditTimeline, []string) {
	out := domain.EditTimeline{Clips: slices.Clone(tl.Clips)}
	var notes []string
	for i := 1; i < len(out.Clips); i++ {
		overlap := out.OverlapSeconds(i)
		if overlap <= 0 {
			continue
		}
		prev, c := &out.Clips[i-1], &out.Clips[i]
		spare := func(c domain.EditClip) float64 {
			if c.SourceSeconds <= 0 {
				return 0
			}
			return max(0, c.SourceSeconds-c.Out)
		}
		users := kept[c.ShotID]
		tail, head, own := 0.0, 0.0, 0.0
		if !shots[prev.ShotID].EditingFixed {
			tail = spare(*prev)
		}
		if !shots[c.ShotID].EditingFixed {
			head, own = c.In, spare(*c)
		}
		if users {
			// The transition stays as the user set it: a longer clip before lets it overlap more.
			overlap = min(c.Transition.Seconds, c.Length()/2, prev.Length())
		}
		covered := min(overlap, math.Floor((tail+head+own)*1000+1e-6)/1000)
		if users {
			if short := overlap - covered; short > 1e-9 {
				notes = append(notes, fmt.Sprintf("クリップ %d の Transition は手動の編集のまま残したため、尺が %.2f 秒短くなります", i+1, short))
			}
		} else {
			switch {
			case covered < min(overlap, MinCoveredTransitionSeconds):
				covered = 0
				c.Transition = domain.Transition{Type: editfx.TransitionCut}
				notes = append(notes, fmt.Sprintf("クリップ %d は Take の余りが足りないため、Transition をハードカットにしました", i+1))
			case covered < overlap:
				c.Transition.Seconds = covered
				notes = append(notes, fmt.Sprintf("クリップ %d の Transition は Take の余りに合わせて %.2f 秒に短くしました", i+1, covered))
			default:
				c.Transition.Seconds = covered // longer clips must not let the overlap grow past what they cover
			}
		}
		after := min(covered, tail)
		before := min(covered-after, head)
		prev.Out = round3(prev.Out + after)
		c.In, c.Out = round3(c.In-before), round3(c.Out+max(0, covered-after-before))
	}
	return out, notes
}

// asHardCuts is tl with every transition a hard cut: its length is that of its clips.
func asHardCuts(tl domain.EditTimeline) domain.EditTimeline {
	out := domain.EditTimeline{Clips: slices.Clone(tl.Clips)}
	for i := range out.Clips {
		out.Clips[i].Transition = domain.Transition{Type: editfx.TransitionCut}
	}
	return out
}

// DefaultMotion gives the clips of a PRODUCT / CM cut that have no Motion a slow push in and pull
// out, alternating clip by clip. Only the clips pick accepts are changed, in place; it returns how many.
func DefaultMotion(clips []domain.EditClip, t domain.ProductionTemplate, pick func(domain.EditClip) bool) int {
	if t != domain.TemplateProductCM {
		return 0
	}
	n := 0
	for i := range clips {
		if clips[i].Motion != (editfx.Motion{}) || !pick(clips[i]) {
			continue
		}
		kind := editfx.MotionPushIn
		if i%2 == 1 {
			kind = editfx.MotionPullOut
		}
		clips[i].Motion = editfx.Motion{Type: kind, Amount: editfx.DefaultMotionAmount, Easing: editfx.EasingSmooth}
		n++
	}
	return n
}

// defaultAnimation is how a required text the Editor Agent lays over the cut appears. The PR mark
// is a disclosure: it is there from the first frame.
func defaultAnimation(r textel.Role) textel.Animation {
	switch r {
	case textel.RolePR:
		return ""
	case textel.RolePrice:
		return textel.AnimationPop
	case textel.RoleCTA:
		return textel.AnimationSlideUp
	}
	return textel.AnimationFade
}
