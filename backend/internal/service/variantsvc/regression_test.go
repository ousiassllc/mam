package variantsvc_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/service/audiosettings"
	"github.com/ousiassllc/mam/backend/internal/service/variantsvc"
)

func TestView_AFailedJobStopsThePatternUntilItsShotHasASelectedTake(t *testing.T) {
	r := newRig(t, true)
	id := r.source()
	r.propose(id)
	_, err := r.svc.Generate(r.ctx, id, nil, false)
	require.NoError(t, err)
	r.run()
	shot := r.gen.started()[0]

	r.exec(`UPDATE job SET status = 'failed' WHERE json_extract(payload, '$.shot_id') = ?`, shot)
	r.exec(`UPDATE shot SET state = 'PLANNING' WHERE id = ?`, shot) // as the handler of a failed job releases it

	view := r.view(id)
	assert.Equal(t, variantsvc.PhaseStopped, view.Items[0].Phase)
	assert.Equal(t, variantsvc.PhaseGenerating, view.Items[1].Phase)

	for _, state := range []string{"GENERATING", "JUDGING", "REPAIRING"} { // the user started the Shot again
		r.exec(`UPDATE shot SET state = ? WHERE id = ?`, state, shot)
		assert.Equal(t, variantsvc.PhaseGenerating, r.view(id).Items[0].Phase, state)
		r.exec(`UPDATE generation_launch SET outcome = 'failed' WHERE shot_id = ?`, shot)
		assert.Equal(t, variantsvc.PhaseGenerating, r.view(id).Items[0].Phase, state+" with a refused launch")
		r.exec(`UPDATE generation_launch SET outcome = 'started' WHERE shot_id = ?`, shot)
	}
	r.exec(`UPDATE shot SET state = 'PLANNING' WHERE id = ?`, shot)

	r.exec(`INSERT INTO prompt_version (id, shot_id, version_number, shot_spec_snapshot) VALUES ('pv', ?, 1, '{}')`, shot)
	r.exec(`INSERT INTO take (id, prompt_version_id, model_name, status) VALUES ('take', 'pv', 'm', 'selected')`)
	r.exec(`UPDATE shot SET selected_take_id = 'take' WHERE id = ?`, shot)
	assert.Equal(t, variantsvc.PhaseGenerating, r.view(id).Items[0].Phase, "the failed job of a finished Shot does not count")

	r.exec(`UPDATE generation_launch SET outcome = 'failed' WHERE shot_id = ?`, shot)
	assert.Equal(t, variantsvc.PhaseGenerating, r.view(id).Items[0].Phase, "nor does its stale launch outcome")
}

func TestGenerate_ChoosingAPatternAgainRetriesItsFailedExport(t *testing.T) {
	r := newRig(t, true)
	id := r.source()
	chosen := []string{r.propose(id).Items[0].VariantID}
	_, err := r.svc.Generate(r.ctx, id, chosen, true)
	require.NoError(t, err)
	r.run()
	child := r.view(id).Items[0].ProjectID
	r.exec(`UPDATE project SET state = 'READY' WHERE id = ?`, child)
	r.exec(`UPDATE variant SET export_error = 'disk full' WHERE child_project_id = ?`, child)

	_, err = r.svc.Generate(r.ctx, id, chosen, false)

	require.NoError(t, err)
	assert.Equal(t, []string{child}, r.exported)
}

func TestConfirm_ConcurrentConfirmationsCannotBothTakeTheRemainingBudget(t *testing.T) {
	r := newRig(t, false)
	id := r.source()
	items := r.propose(id).Items[:2]
	_, err := r.svc.Generate(r.ctx, id, []string{items[0].VariantID, items[1].VariantID}, false)
	require.NoError(t, err)
	r.run()
	e, err := r.svc.Estimate(r.ctx, id, nil)
	require.NoError(t, err)
	r.exec(`UPDATE project SET project_budget_ceiling = ? WHERE id = ?`, e.Lines[0].USD*1.5, id) // one fits, two do not
	tokens := make([]string, len(items))
	for i, item := range items {
		one, err := r.svc.Estimate(r.ctx, id, []string{item.VariantID})
		require.NoError(t, err)
		require.Empty(t, one.OverBudget)
		tokens[i] = one.Token
	}
	// Both calls meet at the audio estimate of the last waiting pattern, right before what is allocated is read. A call that
	// is held back by the other one never arrives, so the wait is bounded.
	last := e.Lines[len(e.Lines)-1].ProjectID
	var arrived atomic.Int32
	both := make(chan struct{})
	r.audio = func(_ context.Context, projectID string, _ audiosettings.Video) (float64, error) {
		if projectID != last {
			return 0, nil
		}
		if arrived.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
		case <-time.After(500 * time.Millisecond):
		}
		return 0, nil
	}
	// The pipeline is not run: Kick only queues the plan jobs.
	errs := make([]error, len(items))
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Go(func() { _, errs[i] = r.svc.Confirm(r.ctx, id, []string{item.VariantID}, tokens[i]) })
	}
	wg.Wait()

	assert.Equal(t, 1, r.count(`SELECT COUNT(*) FROM variant WHERE confirmed_at IS NOT NULL`), "errors: %v", errs)
}
