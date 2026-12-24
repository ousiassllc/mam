// Package takerank orders the judged Takes of a Shot: which one an automatic repair starts from.
package takerank

import "github.com/ousiassllc/mam/backend/internal/domain"

// Scored is a judged Take reduced to what Beats compares.
type Scored struct {
	Score    float64
	HasScore bool
	Lock     bool // the result has a LOCK violation
	High     int  // the number of high-severity Issues
}

// Rank reduces a Judge result to a Scored under the Production Template.
func Rank(r domain.JudgeResult, t domain.ProductionTemplate) Scored {
	sc := Scored{Lock: r.HasLockViolation()}
	sc.Score, sc.HasScore = r.Score(t)
	for _, is := range r.Issues {
		if is.Severity == domain.SeverityHigh {
			sc.High++
		}
	}
	return sc
}

// Beats reports whether a is strictly a better Take to repair from than b: no LOCK violation first,
// then the higher overall score, then fewer high-severity Issues.
func (a Scored) Beats(b Scored) bool {
	switch {
	case a.Lock != b.Lock:
		return !a.Lock
	case a.HasScore != b.HasScore:
		return a.HasScore
	case a.HasScore && a.Score != b.Score:
		return a.Score > b.Score
	}
	return a.High < b.High
}
