// Package candidatepick ranks the Takes of Prompt Candidate Generation by the verdicts of the AI Video Judge. It is a package of its own
// because generation is at its size limit.
package candidatepick

import "github.com/ousiassllc/mam/backend/internal/domain"

// Judged is a Take of Prompt Candidate Generation with the verdict of the Judge.
type Judged struct {
	TakeID   string
	Number   int // 1-based order of the Take within the job
	Strategy domain.CandidateStrategy
	Spec     domain.ShotSpec
	// Result is nil when the Take could not be judged.
	Result *domain.JudgeResult
}

// Severe reports whether the verdict is a serious problem: the Take failed on a LOCK violation or an
// Issue of high severity. Economy Mode retakes only after such a problem.
func Severe(r domain.JudgeResult) bool {
	if r.Result != domain.JudgeFail {
		return false
	}
	for _, is := range r.Issues {
		if is.LockViolation || is.Severity == domain.SeverityHigh {
			return true
		}
	}
	return false
}

// better reports whether a is the better Take than b. It ranks like domain.PickTake, which the
// Judge uses for the AI Pick and for the Take AUTO MODE selects: a Take that passed beats one that
// failed, then the one with the higher mean of the four Take scores wins, then the earlier one. One
// order for both keeps the Selected Take, the AI Pick and the adopted Spec on the same Take. A Take
// that could not be judged is worse than any judged one.
func better(a, b Judged) bool {
	switch {
	case a.Result == nil || b.Result == nil:
		return a.Result != nil && b.Result == nil
	case (a.Result.Result == domain.JudgePass) != (b.Result.Result == domain.JudgePass):
		return a.Result.Result == domain.JudgePass
	}
	if sa, sb := domain.ScoreTake(a.Result.Issues).Overall(), domain.ScoreTake(b.Result.Issues).Overall(); sa != sb {
		return sa > sb
	}
	return a.Number < b.Number
}

// Best returns the Best Take among the judged ones. ok is false when none could be judged.
//
// accepted tells whether the Retry Policy accepts a judged Take (a pass that reaches the Minimum
// acceptance scores). Like TakeRepository.PickBest, which chooses the Take AUTO MODE selects, the Best
// Take is the best of the accepted Takes when there are any; with none, it is the best of all. A nil
// accepted counts every Take as accepted.
func Best(all []Judged, accepted func(domain.JudgeResult) bool) (best Judged, ok bool) {
	anyAccepted := false
	if accepted != nil {
		for _, j := range all {
			if j.Result != nil && accepted(*j.Result) {
				anyAccepted = true
				break
			}
		}
	}
	for _, j := range all {
		if j.Result == nil || (anyAccepted && !accepted(*j.Result)) {
			continue
		}
		if !ok || better(j, best) {
			best, ok = j, true
		}
	}
	return best, ok
}
