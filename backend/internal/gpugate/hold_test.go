package gpugate_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

// A held GPU is given to nobody: a generation waits, then fails once the Hold failed, and runs after the Release.
func TestAHoldKeepsTheGPUUntilItIsReleasedOrFails(t *testing.T) {
	g := gpugate.New(1)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	h := g.Hold()
	waiting, result := make(chan struct{}), make(chan error, 1)
	first := g.Enter("shot-1")
	go func() { result <- first.Acquire(ctx, func() { close(waiting) }) }()
	<-waiting
	assert.True(t, g.Occupied())
	assert.True(t, g.Waiting("shot-1"))
	llm, stop := context.WithCancel(ctx)
	stop()
	_, err := g.Lease(llm, "", nil)
	require.ErrorIs(t, err, context.Canceled, "the LLM does not start while the job may run")

	stuck := &gpugate.StuckError{Endpoint: "box"}
	h.Fail(stuck)
	var got *gpugate.StuckError
	require.True(t, errors.As(<-result, &got))
	first.Leave()

	h.Release()
	next := g.Enter("shot-2")
	defer next.Leave()
	require.NoError(t, next.Acquire(ctx, nil))
}
