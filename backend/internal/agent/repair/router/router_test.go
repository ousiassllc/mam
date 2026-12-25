package router_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/repair/router"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

type decider struct {
	answer decision.Answer
	asked  decision.Request
}

func (d *decider) Configured(decision.Role) bool { return true }

func (d *decider) Decide(_ context.Context, _ decision.Role, req decision.Request) (decision.Result, error) {
	d.asked = req
	return decision.Result{Model: "clef", Answers: map[string]decision.Answer{"strategy": d.answer}}, nil
}

func TestChoose_DecidesOnlyWhenConfidentAndOffersTheCandidates(t *testing.T) {
	candidates := []domain.RepairAction{domain.RepairFullRetake, domain.RepairReferenceRebuild}
	issues := []domain.JudgeIssue{{Type: "product_geometry", Severity: domain.SeverityHigh, Description: "別の商品"}}
	d := &decider{answer: decision.Answer{Choice: string(domain.RepairReferenceRebuild), Confidence: 0.9}}
	front := &router.Front{Decisions: d}

	action, reason, ok := front.Choose(context.Background(), repository.ShotRef{ProjectID: "p"}, issues, candidates)
	assert.True(t, ok)
	assert.Equal(t, domain.RepairReferenceRebuild, action)
	assert.Contains(t, reason, "clef")
	assert.Len(t, d.asked.Questions["strategy"].Criteria, 2)
	assert.NotContains(t, d.asked.State, "別の商品")

	d.answer.Confidence = 0.2
	_, _, ok = front.Choose(context.Background(), repository.ShotRef{}, issues, candidates)
	assert.False(t, ok, "an unsure router leaves the choice to the Repair Agent")

	var none *router.Front
	_, _, ok = none.Choose(context.Background(), repository.ShotRef{}, issues, candidates)
	assert.False(t, ok)
}
