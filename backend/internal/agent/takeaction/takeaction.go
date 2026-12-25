// Package takeaction decides whether a Take may be repaired or judged now: the one decision the server
// refuses with (409) and the Shot card draws its buttons by. It is a package of its own because domain
// is at its size limit.
package takeaction

import "github.com/ousiassllc/mam/backend/internal/domain"

// RepairBlock is why a Take cannot be repaired now; RepairAllowed (the zero value) is "it can".
type RepairBlock int

// The reasons a Repair of a Take is refused (409).
const (
	RepairAllowed   RepairBlock = iota
	RepairNotJudged             // the Take has no Judge result to repair from
	RepairAccepted              // the Take passed the Judge and the Retry Policy: nothing to repair
	RepairBusy                  // the Shot is being generated or repaired
)

// CheckRepair is the one decision whether a Take may be repaired: it needs a Judge result (latest; nil
// when the Take was never judged) that the Retry Policy does not accept, and its Shot must not be Busy.
// The Repair Agent refuses with it (POST /takes/:id/repair is 409 otherwise) and the Shot card draws
// the Repair button only when it returns RepairAllowed.
func CheckRepair(latest *domain.JudgeResult, p domain.EffectivePolicy, t domain.ProductionTemplate, shot domain.ShotState) RepairBlock {
	switch {
	case latest == nil:
		return RepairNotJudged
	case latest.Accepted(p, t):
		return RepairAccepted
	case shot.Busy():
		return RepairBusy
	}
	return RepairAllowed
}

// JudgeBlock is why a Take cannot be judged now; JudgeAllowed (the zero value) is "it can".
type JudgeBlock int

// The reasons an explicit Judge run of a Take is refused (409).
const (
	JudgeAllowed JudgeBlock = iota
	JudgeNoVideo            // the Take has no video file to evaluate
	JudgePending            // a Judge run of the Take is already queued or running
	JudgeBusy               // the Shot is being generated or repaired
)

// CheckJudge is the one decision whether a Take may be judged now (POST /takes/:id/judge): it needs a
// video, no Judge run of its own in flight (pending) and a Shot that is not Busy. The route refuses with
// it (409 otherwise) and the Shot card draws the Judge button only when it returns JudgeAllowed.
func CheckJudge(t domain.Take, pending bool, shot domain.ShotState) JudgeBlock {
	switch {
	case t.FilePath == "":
		return JudgeNoVideo
	case pending:
		return JudgePending
	case shot.Busy():
		return JudgeBusy
	}
	return JudgeAllowed
}
