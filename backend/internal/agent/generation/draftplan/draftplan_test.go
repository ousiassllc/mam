package draftplan_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/generation/draftplan"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
)

func target(m domain.ModelName, r string) modeladapter.VideoTarget {
	return modeladapter.VideoTarget{Model: m, Resolution: r}
}

func TestLow_PicksTheLowestResolutionTheModelSupportsAndPrices(t *testing.T) {
	cfg := modeladapter.DefaultConfig()
	assert.Equal(t, target(domain.ModelSeedance2, "480p"), draftplan.Low(cfg, target(domain.ModelSeedance2, "1080p")))
	assert.Equal(t, target(domain.ModelSeedance2, "480p"), draftplan.Low(cfg, target(domain.ModelSeedance2, "480p")), "already the lowest")
	assert.Equal(t, target(domain.ModelRunwayGen45, "720p"), draftplan.Low(cfg, target(domain.ModelRunwayGen45, "720p")), "a model with one size keeps it")

	// A resolution without a price would be estimated as free: it is not picked for a model whose price is known.
	m := cfg.Models[domain.ModelSeedance2]
	m.CostPerSecond = map[string]float64{"720p": 0.1, "1080p": 0.2}
	cfg.Models = map[domain.ModelName]modeladapter.ModelConfig{domain.ModelSeedance2: m}
	assert.Equal(t, "720p", draftplan.Low(cfg, target(domain.ModelSeedance2, "1080p")).Resolution)
}

func TestApply_LowersTheRoutesOfADraftProjectOnlyAndFullTakesThemBack(t *testing.T) {
	cfg := modeladapter.DefaultConfig()
	policy := domain.ProjectPolicy{Quality: domain.QualityBalanced}

	same, mark := draftplan.Apply(cfg, policy, "")
	assert.Equal(t, cfg.Policies[domain.QualityBalanced], same.Policies[domain.QualityBalanced])
	assert.Empty(t, mark.Stage)

	policy.Draft = true
	low, mark := draftplan.Apply(cfg, policy, "")
	assert.Equal(t, draft.StageDraft, mark.Stage)
	assert.Equal(t, "480p", low.Policies[domain.QualityBalanced].Primary.Resolution)
	for _, c := range low.Routing.Candidates[domain.QualityBalanced] {
		if c.Model == domain.ModelSeedance2 {
			assert.Equal(t, "480p", c.Resolution, "routing cannot bring the full resolution back")
		}
	}
	assert.Equal(t, "720p", cfg.Policies[domain.QualityBalanced].Primary.Resolution, "the running setting is not changed")
	assert.Equal(t, "720p", draftplan.Full(cfg, domain.QualityBalanced, domain.ModelSeedance2).Resolution)
}
