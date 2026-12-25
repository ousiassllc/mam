package modelroutetest_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/modelroute/routetest"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestOrchestrator_APartialRegenerationOfAFinalTakeIsNotMadeAsADraft(t *testing.T) {
	r := newRig(t, func(cfg *modeladapter.Config) { // a video model with a lower resolution to draft at
		for q := range cfg.Policies {
			target := modeladapter.VideoTarget{Model: routetest.LocalVideo, Resolution: "720p"}
			cfg.Policies[q] = modeladapter.PolicyRoute{Primary: target, Fallback: target}
		}
	})
	ctx := context.Background()
	ref, err := r.gens.GetShot(ctx, r.shotID)
	require.NoError(t, err)
	resolution := func(full bool) string {
		s, err := r.orch.RegenerationStrategy(ctx, ref, generation.Regeneration{Action: domain.RepairPartialRegeneration, FullResolution: full})
		require.NoError(t, err)
		return s.Primary.Resolution
	}
	final := resolution(false)

	require.NoError(t, r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE project SET draft_generation = 1`)
		return err
	}))

	assert.NotEqual(t, final, resolution(false), "a regeneration in a draft Project is a draft")
	assert.Equal(t, final, resolution(true), "a part spliced into a final Take is made at the final resolution")
}
