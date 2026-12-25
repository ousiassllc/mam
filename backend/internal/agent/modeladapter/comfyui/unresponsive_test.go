package comfyui_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyuitest"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
)

// A ComfyUI that stops answering after it took the job ends the call within the unresponsive limit, not after hours.
func TestAServerThatStopsAnsweringEndsTheCall(t *testing.T) {
	f := comfyuitest.New(t)
	f.Hold, f.NoSocket, f.MuteAfterPrompt = make(chan struct{}), true, true
	t.Cleanup(func() { close(f.Hold) })
	b := backend(t, f, "txt2img-sdxl", nil)
	b.Client.Unresponsive = 300 * time.Millisecond
	var told atomic.Int32
	b.Client.OnUnresponsive = func() { told.Add(1) }

	_, err := b.GenerateImage(ctx(t), "", modeladapter.ImageRequest{Prompt: "x", AspectRatio: "16:9"})

	var silent *localcfg.UnresponsiveError
	require.ErrorAs(t, err, &silent)
	assert.False(t, modeladapter.IsUnavailable(err), "the Adapter must not repeat it")
	assert.EqualValues(t, 1, told.Load())
}

// An unreadable GET /queue no longer keeps a job without progress for ever.
func TestAnUnreadableQueueDoesNotKeepAStalledJobForEver(t *testing.T) {
	f := comfyuitest.New(t)
	f.Hold, f.NoSocket, f.QueueStatus = make(chan struct{}), true, 500
	t.Cleanup(func() { close(f.Hold) })
	b := backend(t, f, "txt2img-sdxl", nil)
	b.Client.Stall, b.Client.Unresponsive = 100*time.Millisecond, 200*time.Millisecond

	_, err := b.GenerateImage(ctx(t), "", modeladapter.ImageRequest{Prompt: "x", AspectRatio: "16:9"})

	var stalled *localcfg.TimeoutError
	require.ErrorAs(t, err, &stalled)
	assert.True(t, stalled.Stalled)
}

// Cancelling one call cancels its own prompt on the server and no other.
func TestCancellingACallCancelsOnlyItsPrompt(t *testing.T) {
	f := comfyuitest.New(t)
	f.Hold = make(chan struct{})
	b := backend(t, f, "txt2img-sdxl", nil)
	req := modeladapter.ImageRequest{Prompt: "x", AspectRatio: "16:9"}
	first, cancel := context.WithCancel(ctx(t))
	done, other := make(chan error, 1), make(chan error, 1)
	go func() { _, err := b.GenerateImage(first, "", req); done <- err }()
	require.Eventually(t, func() bool { return len(f.Submitted()) == 1 }, 10*time.Second, time.Millisecond)
	go func() { _, err := b.GenerateImage(ctx(t), "", req); other <- err }()
	require.Eventually(t, func() bool { return len(f.Submitted()) == 2 }, 10*time.Second, time.Millisecond)

	cancel()
	require.ErrorIs(t, <-done, context.Canceled)
	assert.Equal(t, []string{f.PromptID(0)}, f.Cancelled())
	close(f.Hold)
	assert.NoError(t, <-other)
}
