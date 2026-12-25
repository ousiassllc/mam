package refgate_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refgate"
	"github.com/ousiassllc/mam/backend/internal/domain/refreview"
)

// decider answers one verdict after another; the last one repeats.
type decider struct {
	off      bool
	err      error
	verdicts []decision.Answer
	asked    int
}

func (d *decider) Configured(decision.Role) bool { return !d.off }

func (d *decider) Decide(_ context.Context, _ decision.Role, _ decision.Request) (decision.Result, error) {
	d.asked++
	if d.err != nil {
		return decision.Result{}, d.err
	}
	v := d.verdicts[min(d.asked-1, len(d.verdicts)-1)]
	return decision.Result{Model: "judge", Answers: map[string]decision.Answer{
		"verdict": v, "shape": {Noul: 0.9}, "colour": {Noul: 0.9}, "logo": {Noul: 0.1}, "label": {Noul: 0.9},
	}}, nil
}

var (
	same      = decision.Answer{Choice: "same", Confidence: 0.9}
	different = decision.Answer{Choice: "different", Confidence: 0.9}
	notShown  = decision.Answer{Choice: "not_shown", Confidence: 0.9}
	doubtful  = decision.Answer{Choice: "different", Confidence: 0.3}
)

func run(t *testing.T, d *decider, required bool, fail int) (*refreview.Review, bool, []string, int) {
	t.Helper()
	var corrections []string
	discarded := 0
	review, fallback, err := refgate.Run(context.Background(), d, slog.New(slog.DiscardHandler),
		refgate.Subject{Photos: []decision.Image{{MimeType: "image/png"}}, Required: required},
		func(_ context.Context, correction string) (decision.Image, error) {
			corrections = append(corrections, correction)
			if len(corrections) == fail {
				return decision.Image{}, errors.New("budget")
			}
			return decision.Image{}, nil
		}, func() { discarded++ })
	require.NoError(t, err)
	return review, fallback, corrections, discarded
}

func TestRun_ARejectedImageIsMadeAgainWithACorrectionUntilItPasses(t *testing.T) {
	review, fallback, corrections, discarded := run(t, &decider{verdicts: []decision.Answer{different, same}}, true, 0)
	assert.False(t, fallback)
	assert.Equal(t, refreview.Passed, review.Status)
	assert.Equal(t, 2, review.Attempts)
	assert.Equal(t, []string{"ロゴ"}, review.Reasons)
	require.Len(t, corrections, 2)
	assert.Contains(t, corrections[1], "logo")
	assert.Equal(t, 1, discarded)
}

func TestRun_TheRetriesAreBoundedAndEndInTheSuppliedPhoto(t *testing.T) {
	review, fallback, corrections, discarded := run(t, &decider{verdicts: []decision.Answer{different}}, true, 0)
	assert.True(t, fallback)
	assert.Equal(t, refreview.Fallback, review.Status)
	assert.Len(t, corrections, 1+refgate.MaxRetries)
	assert.Equal(t, 1+refgate.MaxRetries, discarded, "no rejected image is kept")

	review, fallback, _, _ = run(t, &decider{verdicts: []decision.Answer{different}}, true, 2)
	assert.True(t, fallback, "a retry that cannot be made falls back too")
	assert.Equal(t, 1, review.Attempts)
}

func TestRun_DoubtAnUnavailableModelAndAShotWithoutTheProductPass(t *testing.T) {
	review, fallback, _, _ := run(t, &decider{verdicts: []decision.Answer{doubtful}}, true, 0)
	assert.False(t, fallback)
	assert.Equal(t, refreview.Unsure, review.Status)

	review, fallback, corrections, _ := run(t, &decider{err: errors.New("no API key")}, true, 0)
	assert.False(t, fallback)
	assert.Equal(t, refreview.Unreviewed, review.Status)
	assert.Len(t, corrections, 1)

	review, fallback, _, _ = run(t, &decider{verdicts: []decision.Answer{notShown}}, false, 0)
	assert.False(t, fallback, "a keyframe need not show the product")
	assert.Equal(t, refreview.Passed, review.Status)
	_, fallback, _, _ = run(t, &decider{verdicts: []decision.Answer{notShown}}, true, 0)
	assert.True(t, fallback, "a product reference must")

	d := &decider{off: true}
	review, fallback, corrections, _ = run(t, d, true, 0)
	assert.Nil(t, review)
	assert.False(t, fallback)
	assert.Len(t, corrections, 1)
	assert.Zero(t, d.asked)
}
