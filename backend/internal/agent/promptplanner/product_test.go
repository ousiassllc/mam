package promptplanner_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/promptplanner"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestPlan_AProductCommercialsStabilityFirstAsksForASmallMoveAndOthersDoNotChange(t *testing.T) {
	asked := func(template domain.ProductionTemplate, strategy domain.CandidateStrategy) string {
		f := &fakeLLM{answer: good}
		in := input()
		in.Template, in.Strategy = template, strategy
		_, err := promptplanner.New(f).Plan(context.Background(), in)
		require.NoError(t, err)
		return f.user
	}

	product := asked(domain.TemplateProductCM, domain.CandidateStabilityFirst)
	assert.Contains(t, product, "slow_push_in")
	assert.Contains(t, product, "rising steam, water droplets")
	assert.Contains(t, product, "printed lettering never change")
	assert.NotContains(t, product, "static or very slow camera")

	for _, template := range []domain.ProductionTemplate{domain.TemplateDrama, domain.TemplateSNSShort, domain.TemplateAnime} {
		assert.Contains(t, asked(template, domain.CandidateStabilityFirst), "Use a static or very slow camera", template)
		assert.NotContains(t, asked(template, domain.CandidateStabilityFirst), "slow_push_in", template)
	}
	assert.NotContains(t, asked(domain.TemplateProductCM, domain.CandidateDynamicCamera), "slow_push_in")
}
