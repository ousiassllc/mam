// Package router is the front stage of the Repair Agent: the decision model of the role repair_router chooses the
// repair strategy among the candidates of the rules. When it is not confident, or cannot be called, the rules and
// the Repair Agent choose as they did before.
package router

import (
	"context"
	"errors"
	"log/slog"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refgate"
	"github.com/ousiassllc/mam/backend/internal/agent/jev"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

const minConfidence = 0.6

// Front is the router. A nil *Front, or a role without a model, never decides.
type Front struct {
	Decisions refgate.Decider
	// Look gives the client's product photos followed by the Keyframe of the Shot, so that the model can tell that
	// the references themselves are wrong. Optional.
	Look   func(ctx context.Context, ref repository.ShotRef) []decision.Image
	Logger *slog.Logger
}

// Configured reports whether a repair router is assigned.
func (f *Front) Configured() bool {
	return f != nil && f.Decisions != nil && f.Decisions.Configured(decision.RoleRepairRouter)
}

// Choose asks which candidate fits the Issues. Only structured Issue fields are sent. ok is false when the model
// did not decide.
func (f *Front) Choose(ctx context.Context, ref repository.ShotRef, issues []domain.JudgeIssue, candidates []domain.RepairAction) (domain.RepairAction, string, bool) {
	if len(candidates) < 2 || !f.Configured() {
		return "", "", false
	}
	criteria := make(map[string]string, len(candidates))
	for _, a := range candidates {
		criteria[string(a)] = jev.Rubric(a)
	}
	var images []decision.Image
	if f.Look != nil {
		images = f.Look(ctx, ref)
	}
	res, err := f.Decisions.Decide(ctx, decision.RoleRepairRouter, decision.Request{
		Scope: decision.Scope{ProjectID: ref.ProjectID, ShotID: ref.Shot.ID}, Images: images,
		State: map[string]any{"issues": jev.Structured(issues)},
		Questions: map[string]decision.Question{"strategy": {
			Type: decision.TypeChoice, Criteria: criteria,
			Instructions: "Which repair strategy fits the issues found in this AI-generated video take? When images are attached, the last one " +
				"is the reference keyframe and those before it are the client's product photos: if the keyframe shows a different product, the references have to be rebuilt.",
		}},
	})
	if err != nil {
		if !errors.Is(err, decision.ErrNotConfigured) && f.Logger != nil {
			f.Logger.Warn("repair router failed; the Repair Agent decides", "shot_id", ref.Shot.ID, "err", err)
		}
		return "", "", false
	}
	a := res.Answers["strategy"]
	if a.Confidence < minConfidence {
		return "", "", false
	}
	return domain.RepairAction(a.Choice), "the repair router (" + res.Model + ") chose it", true
}
