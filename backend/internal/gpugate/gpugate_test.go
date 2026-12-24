package gpugate_test

import (
	"context"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

func TestGate_OneRunsAndTheNextIsReportedAsWaiting(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gpugate.New(1)
		a := g.Enter("shot-a")
		require.NoError(t, a.Acquire(t.Context(), nil))
		b := g.Enter("shot-b")
		var granted bool
		go func() { granted = b.Acquire(t.Context(), nil) == nil }()
		synctest.Wait()

		assert.False(t, granted)
		assert.True(t, g.Waiting("shot-b"))
		assert.False(t, g.Waiting("shot-a"))

		a.Leave()
		synctest.Wait()
		assert.True(t, granted)
		assert.False(t, g.Waiting("shot-b"))
		b.Leave()
	})
}

// A generation that is merely queued keeps the LLM from starting, and a running LLM call keeps the generation from starting.
func TestGate_LeaseAndGenerationExcludeEachOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gpugate.New(1)
		release, err := g.Lease(t.Context(), "", nil)
		require.NoError(t, err)
		gen := g.Enter("s")
		var running, leased bool
		go func() { running = gen.Acquire(t.Context(), nil) == nil }()
		synctest.Wait()
		assert.False(t, running, "the LLM call in flight is not cut under")

		go func() {
			done, err := g.Lease(t.Context(), "", nil)
			if err == nil {
				leased = true
				done()
			}
		}()
		release()
		synctest.Wait()
		assert.True(t, running)
		assert.False(t, leased, "no LLM call while the generation is in progress")

		gen.Leave()
		synctest.Wait()
		assert.True(t, leased)
	})
}

func TestGate_ACancelledWaiterLeavesTheLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gpugate.New(1)
		a := g.Enter("a")
		require.NoError(t, a.Acquire(t.Context(), nil))
		ctx, cancel := context.WithCancel(t.Context())
		b, c := g.Enter("b"), g.Enter("c")
		var bErr error
		var cRuns bool
		go func() { bErr = b.Acquire(ctx, nil); b.Leave() }()
		synctest.Wait()
		go func() { cRuns = c.Acquire(t.Context(), nil) == nil }()
		synctest.Wait()

		cancel()
		synctest.Wait()
		assert.ErrorIs(t, bErr, context.Canceled)
		a.Leave()
		synctest.Wait()
		assert.True(t, cRuns, "the one behind the cancelled one goes on")
		c.Leave()
	})
}

func TestGate_BlockHoldsGrantsBack(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gpugate.New(1)
		unblock := g.Block()
		a := g.Enter("a")
		var running bool
		go func() { running = a.Acquire(t.Context(), nil) == nil }()
		synctest.Wait()
		assert.False(t, running)
		assert.True(t, g.Waiting("a"))
		unblock()
		synctest.Wait()
		assert.True(t, running)
		a.Leave()
	})
}

// An owner whose Lease waits for a generation is waiting for the GPU until it gets the lease or gives up.
func TestLease_TheOwnerIsWaitingWhileItWaits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := gpugate.New(1)
		ticket := g.Enter("other")
		ctx, cancel := context.WithCancel(t.Context())
		go func() { _, _ = g.Lease(ctx, "shot", nil) }()
		synctest.Wait()
		assert.True(t, g.Waiting("shot"))

		cancel()
		synctest.Wait()
		assert.False(t, g.Waiting("shot"))
		ticket.Leave()
	})
}
