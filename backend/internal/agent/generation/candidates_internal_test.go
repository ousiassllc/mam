package generation

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestPlannedTakes_FollowsTheModeAndTheRetryPolicyOfTheQualityPolicy(t *testing.T) {
	plan := func(q domain.QualityPolicy, takes int) int {
		eff := domain.ProjectPolicy{Quality: q}.Effective()
		return PlannedTakes(domain.ModeOf(q), eff, Strategy{Takes: takes})
	}
	// MAX QUALITY (Quality Mode): every strategy at once, fewer when the budget allows fewer Takes.
	assert.Equal(t, 3, plan(domain.QualityMaxQuality, 4))
	assert.Equal(t, 2, plan(domain.QualityMaxQuality, 2))
	assert.Equal(t, 1, plan(domain.QualityMaxQuality, 0), "at least one")
	// BALANCED: the first Candidate plus the retries (2), up to one per strategy.
	assert.Equal(t, 3, plan(domain.QualityBalanced, 1))
	// FAST (Economy Mode): one Take plus the retries (1).
	assert.Equal(t, 2, plan(domain.QualityFast, 2))
}

func TestModeOf_TiesTheGenerationModeToTheQualityPolicy(t *testing.T) {
	assert.Equal(t, domain.ModeQuality, domain.ModeOf(domain.QualityMaxQuality))
	assert.Equal(t, domain.ModeBalanced, domain.ModeOf(domain.QualityBalanced))
	assert.Equal(t, domain.ModeEconomy, domain.ModeOf(domain.QualityFast))
}

func TestAspectRatio_TakesEveryBriefAspectRatio(t *testing.T) {
	for _, r := range domain.BriefAspectRatios() {
		assert.Equal(t, r, aspectRatio(domain.Brief{AspectRatio: "縦 " + r}))
	}
}
