package modelroute_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/modelroute"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestLongestClip_IsTheLongerOfThePrimaryAndTheAlternative(t *testing.T) {
	cfg := modeladapter.DefaultConfig()
	cfg.Policies = map[domain.QualityPolicy]modeladapter.PolicyRoute{domain.QualityBalanced: {
		Primary:  modeladapter.VideoTarget{Model: domain.ModelKling3},
		Fallback: modeladapter.VideoTarget{Model: domain.ModelSeedance2},
	}}
	assert.Equal(t, 12.0, modelroute.LongestClip(cfg, domain.QualityBalanced))
	assert.Zero(t, modelroute.LongestClip(cfg, domain.QualityFast), "no route: no limit is known")
}
