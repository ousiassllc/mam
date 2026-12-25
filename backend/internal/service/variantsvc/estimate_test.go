package variantsvc_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/audiosettings"
	"github.com/ousiassllc/mam/backend/internal/service/variantsvc"
)

// generated chooses every pattern of a new proposal and lets their planning run.
func (r *rig) generated(projectID string) []variantsvc.Item {
	r.t.Helper()
	r.propose(projectID)
	_, err := r.svc.Generate(r.ctx, projectID, nil, false)
	require.NoError(r.t, err)
	r.run()
	return r.view(projectID).Items
}

func (r *rig) generatingIn(projectID string) int {
	r.t.Helper()
	return r.count(`SELECT COUNT(*) FROM shot s JOIN scene c ON c.id = s.scene_id WHERE c.project_id = ? AND s.state = 'GENERATING'`, projectID)
}

func TestConfirm_OverBudgetTheChosenFewerPatternsAreEstimatedAndStartAlone(t *testing.T) {
	r := newRig(t, false)
	id := r.source()
	items := r.generated(id)
	all, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	r.exec(`UPDATE project SET project_budget_ceiling = ? WHERE id = ?`, all.Lines[0].USD*1.5, id)

	chosen := []string{items[1].VariantID}
	e, err := r.svc.Estimate(r.ctx, id, chosen)
	require.NoError(t, err)
	assert.Empty(t, e.OverBudget)
	assert.InDelta(t, all.Lines[1].USD, e.TotalUSD, 1e-9)

	_, err = r.svc.Confirm(r.ctx, id, nil, e.Token)
	require.Error(t, err, "the token is that of the chosen patterns only")
	_, err = r.svc.Confirm(r.ctx, id, chosen, e.Token)
	require.NoError(t, err)
	r.run()

	assert.Len(t, r.gen.started(), 2)
	assert.Equal(t, 2, r.generatingIn(items[1].ProjectID))
}

func TestConfirm_APatternWhosePlanningFailedDoesNotBlockTheOthers(t *testing.T) {
	r := newRig(t, false)
	id := r.source()
	r.propose(id)
	_, err := r.svc.Generate(r.ctx, id, nil, false)
	require.NoError(t, err)
	items := r.view(id).Items
	// The planning job of C is lost: C never gets a plan.
	r.jobs.queue = r.jobs.queue[:2]
	r.failed[items[2].ProjectID] = true
	r.run()

	e, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	require.True(t, e.Ready)
	assert.True(t, e.Lines[2].Failed)
	assert.InDelta(t, e.Lines[0].USD+e.Lines[1].USD, e.TotalUSD, 1e-9)
	_, err = r.svc.Confirm(r.ctx, id, nil, e.Token)
	require.NoError(t, err)
	r.run()
	assert.Len(t, r.gen.started(), 4)
}

func TestEstimate_AWaitingPatternOfAnEarlierProposalCanStillBeConfirmed(t *testing.T) {
	r := newRig(t, false)
	id := r.source()
	items := r.propose(id).Items
	_, err := r.svc.Generate(r.ctx, id, []string{items[0].VariantID}, false)
	require.NoError(t, err)
	r.run()
	child := r.view(id).Items[0].ProjectID
	r.propose(id)

	e, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	require.Len(t, e.Lines, 1)
	assert.True(t, e.Lines[0].Earlier)
	_, err = r.svc.Confirm(r.ctx, id, nil, e.Token)
	require.NoError(t, err)
	r.run()
	assert.Equal(t, 2, r.generatingIn(child))
}

type paidVoice struct{}

func (paidVoice) Synthesize(context.Context, domain.VoiceLine) (audiodirector.Speech, error) {
	return audiodirector.Speech{}, nil
}

func (paidVoice) Compose(context.Context, string, float64) (audiodirector.Speech, error) {
	return audiodirector.Speech{}, nil
}

type storedKeys map[string]bool

func (k storedKeys) Configured(provider string) (bool, error) { return k[provider], nil }

func TestGenerate_LocalVideoWithPaidAudioWaitsForTheConfirmation(t *testing.T) {
	r := newRig(t, true)
	r.audio = audiosettings.New("", nil, storedKeys{"elevenlabs": true}).Estimator(audiodirector.Providers{Speech: paidVoice{}, Music: paidVoice{}}, nil)
	id := r.source()

	r.generated(id)

	assert.Empty(t, r.gen.started())
	e, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	// BALANCED without a Sounds provider: 4 characters of speech and 10 seconds of music.
	want := audiodirector.DefaultPrices().TTS("おはよう") + audiodirector.DefaultPrices().Music(10)
	assert.InDelta(t, want, e.Lines[0].AudioUSD, 1e-9)
	assert.InDelta(t, 3*want, e.TotalUSD, 1e-9)
	_, err = r.svc.Confirm(r.ctx, id, nil, e.Token)
	require.NoError(t, err)
	r.run()
	assert.Len(t, r.gen.started(), 6)
}

func TestGenerate_WithoutAStoredKeyNoAudioIsBilledAndLocalPatternsGetNoneOfTheCeiling(t *testing.T) {
	r := newRig(t, true)
	r.audio = audiosettings.New("", nil, storedKeys{}).Estimator(audiodirector.Providers{Speech: paidVoice{}, Music: paidVoice{}}, nil)
	id := r.source()
	r.exec(`UPDATE project SET project_budget_ceiling = 5 WHERE id = ?`, id)

	items := r.generated(id)

	assert.Len(t, r.gen.started(), 6)
	assert.Equal(t, 3, r.count(`SELECT COUNT(*) FROM project WHERE id <> ? AND project_budget_ceiling = 0`, id), items)
}
