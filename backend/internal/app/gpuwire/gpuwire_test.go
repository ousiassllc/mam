package gpuwire_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/app/gpuwire"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

type llm struct{ err error }

func (l llm) BeforeGeneration(context.Context) error { return l.err }

// A server that stays on the GPU stops a generation on this PC; a generation on another PC, or any other failure, goes on.
func TestReleaseStopsOnlyAGenerationThatNeedsThisGPU(t *testing.T) {
	held := &gpugate.ReleaseError{Label: "llama.cpp", Err: errors.New("still running")}
	urls := map[string]string{"here": "http://127.0.0.1:8188", "there": "http://192.0.2.1:8188"}
	release := func(err error, endpoint string) error {
		return gpuwire.Release(llm{err}, func(e string) string { return urls[e] }, slog.New(slog.DiscardHandler))(context.Background(), endpoint)
	}

	assert.ErrorIs(t, release(held, "here"), held)
	assert.NoError(t, release(held, "there"))
	assert.NoError(t, release(errors.New("the server at the address did not unload"), "here"))
}

type countingLLM struct{ calls *int }

func (l countingLLM) BeforeGeneration(context.Context) error { *l.calls++; return nil }

// A generation on another PC does not use this GPU: the LLM servers of mam are left alone (one may be answering a call).
func TestReleaseLeavesTheServerRunningForAGenerationOnAnotherPC(t *testing.T) {
	calls := 0
	urls := map[string]string{"here": "http://127.0.0.1:8188", "lan": "http://192.0.2.1:8188"}
	release := gpuwire.Release(countingLLM{&calls}, func(e string) string { return urls[e] }, slog.New(slog.DiscardHandler))

	require.NoError(t, release(context.Background(), "lan"))
	assert.Zero(t, calls)
	require.NoError(t, release(context.Background(), "here"))
	assert.Equal(t, 1, calls)
}
