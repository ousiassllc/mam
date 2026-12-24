// Package minimaxtest_test tests the local MiniMax H3 entries of the catalog (Issue #1307). It is a package of its own because the directory of the
// catalog is full (linterly).
package minimaxtest_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/modellicense"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
)

// The weights are offered under the MiniMax H3 Community License, which does not apply in the US, the EU, the UK and Korea and limits commercial
// use by revenue: both entries say so and ask for the consent. The files are the pinned Comfy-Org ones, and the two entries share all but the
// diffusion model (and the first/last frame LoRA).
func TestLocalMiniMaxH3IsConditionalAndNotForTheExcludedTerritories(t *testing.T) {
	c := catalog.Default()
	fl, ok := c.Model("minimax-h3-16gb")
	require.True(t, ok)
	ref, ok := c.Model("minimax-h3-ref2va-16gb")
	require.True(t, ok)
	for _, m := range []catalog.Model{fl, ref} {
		assert.Equal(t, catalog.TierAdvanced, m.Tier, m.ID)
		assert.True(t, m.ConsentRequired, m.ID)
		assert.Equal(t, modellicense.Conditional, m.License.Commercial, m.ID)
		assert.Equal(t, []string{"US", "EU", "GB", "KR"}, m.License.ExcludedRegions, m.ID)
		assert.Contains(t, m.License.CommercialCondition, "2,000 万米ドル", m.ID)
		assert.Equal(t, 16, m.VRAM.MinGB, m.ID)
		assert.True(t, m.VRAM.Estimate, m.ID+": not measured")
		assert.Contains(t, m.Description, "実機では未検証", m.ID)
		for _, f := range m.Files {
			assert.Contains(t, f.URL, "/Comfy-Org/MiniMax-H3/resolve/7361244d1a5a44bb6d1b3e72b9b2fe3d7bba968e/", m.ID+" "+f.Name)
		}
	}
	shared := map[string]bool{}
	for _, f := range fl.Files {
		shared[f.Path()] = true
	}
	var own []string
	for _, f := range ref.Files {
		if !shared[f.Path()] {
			own = append(own, f.Name)
		}
	}
	assert.Equal(t, []string{"minimax_h3_ref2va_pruned_w6a8.safetensors"}, own)
}
