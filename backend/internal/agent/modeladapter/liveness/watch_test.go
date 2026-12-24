package liveness_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/liveness"
)

var errTimeout = errors.New("timeout")

func TestAJobThatStaysInOneStateTooLongIsGivenUp(t *testing.T) {
	ctx, w := liveness.NewWatch(context.Background(), time.Minute)
	defer w.Stop()
	w.Stuck = time.Nanosecond // the limit is at least an hour: the test shortens it

	err := liveness.Poll(ctx, time.Second, errTimeout, func(ctx context.Context) (bool, error) {
		liveness.Seen(ctx, "queued")
		return false, nil
	})

	// The state is stamped in whole seconds: the first answer is already "stayed for the limit".
	var stuck *liveness.StuckError
	require.ErrorAs(t, err, &stuck)
	require.ErrorIs(t, err, errTimeout)
	assert.Equal(t, "queued", stuck.State)
}

func TestAnAnsweringJobOutlivesTheSilenceLimitAndASilentOneDoesNot(t *testing.T) {
	const silent = 200 * time.Millisecond
	ctx, w := liveness.NewWatch(context.Background(), silent)
	defer w.Stop()
	start := time.Now()

	require.NoError(t, liveness.Poll(ctx, 20*time.Millisecond, errTimeout, func(context.Context) (bool, error) {
		return time.Since(start) > 3*silent, nil
	}), "every answer starts the silence over")

	err := liveness.Poll(ctx, time.Millisecond, errTimeout, func(ctx context.Context) (bool, error) {
		<-ctx.Done() // no answer
		return false, ctx.Err()
	})
	require.Error(t, err)
	var quiet *liveness.SilentError
	require.ErrorAs(t, context.Cause(ctx), &quiet)
}
