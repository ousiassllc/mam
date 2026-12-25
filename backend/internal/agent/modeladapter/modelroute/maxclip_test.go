package modelroute_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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
	assert.Equal(t, 12.0, modelroute.Env{Config: cfg}.LongestClip(domain.QualityBalanced))
	assert.Zero(t, modelroute.Env{Config: cfg}.LongestClip(domain.QualityFast), "no route: no limit is known")
}

// A fallback without an API key must not let the Director plan Shots the usable primary cannot hold, nor take such a Shot at generation.
func TestLongestClipAndVideo_LeaveOutAnUnusableFallback(t *testing.T) {
	env := observed(t)
	route := modeladapter.PolicyRoute{
		Primary:  modeladapter.VideoTarget{Model: localVideo, Resolution: "720p"},
		Fallback: modeladapter.VideoTarget{Model: domain.ModelKling3, Resolution: "720p"},
	}
	env.Config.Policies = map[domain.QualityPolicy]modeladapter.PolicyRoute{domain.QualityBalanced: route}

	assert.Equal(t, 5.0, env.LongestClip(domain.QualityBalanced))
	pick, err := env.Video(domain.QualityBalanced, modelroute.VideoNeed{Seconds: 7, Keyframe: true, Shot: true})
	require.NoError(t, err)
	assert.Equal(t, route.Primary, pick.Route.Fallback)
}
