package localbackends_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui/promptqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localhttp"
	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

// acquireWithin asks the gate for a slot and gives it back, waiting at most d.
func acquireWithin(t *testing.T, g *gpugate.Gate, d time.Duration) error {
	c, cancel := context.WithTimeout(t.Context(), d)
	defer cancel()
	tk := g.Enter("next")
	defer tk.Leave()
	return tk.Acquire(c, nil)
}

// A job the server does not take out of its queue keeps the GPU from the next one until it is gone.
func TestAJobNotSeenToStopKeepsTheGPU(t *testing.T) {
	r := startStallRun(t)
	defer close(r.f.Hold)
	gate := gpugate.New(1)
	b := backend(t, r.f, r.clock)
	b.Client.Unresponsive, b.Client.Hold = 100*time.Millisecond, gate.Hold
	c, cancel := context.WithCancel(ctx(t))
	done := make(chan error, 1)
	go func() {
		_, err := b.GenerateImage(c, "", modeladapter.ImageRequest{Prompt: "x", AspectRatio: "1:1"})
		done <- err
	}()
	require.Eventually(t, func() bool { return len(r.f.Submitted()) == 2 }, 5*time.Second, time.Millisecond)
	id := r.f.PromptID(1)
	r.f.Lock()
	r.f.Running, r.f.IgnoreCancel = []string{id}, 1<<30
	r.f.Unlock()

	cancel()
	require.Error(t, <-done)
	assert.True(t, gate.Occupied(), "the call is over, the GPU is not free")

	var stuck *gpugate.StuckError
	require.ErrorAs(t, acquireWithin(t, gate, 5*time.Second), &stuck, "a waiting job fails instead of waiting for ever")

	r.f.Lock()
	r.f.Running = nil
	r.f.Unlock()
	require.Eventually(t, func() bool { return !gate.Occupied() }, 5*time.Second, time.Millisecond)
	require.NoError(t, acquireWithin(t, gate, time.Second))
}

// A server that stops answering ends the call within its unresponsive limit: the cancellation, which cannot be confirmed,
// goes on behind it with the GPU held.
func TestASilentServerEndsTheCallWithinTheLimit(t *testing.T) {
	r := startStallRun(t)
	defer close(r.f.Hold)
	gate := gpugate.New(1)
	b := backend(t, r.f, r.clock)
	b.Client.Now = nil // the limit is measured in real time here
	b.Client.Unresponsive, b.Client.Hold = time.Second, gate.Hold
	r.f.Lock()
	r.f.MuteAfterPrompt = true // the first run's job was accepted: every request from now on hangs
	r.f.Unlock()
	start := time.Now()

	_, err := b.GenerateImage(ctx(t), "", modeladapter.ImageRequest{Prompt: "x", AspectRatio: "1:1"})

	var silent *localcfg.UnresponsiveError
	require.ErrorAs(t, err, &silent)
	assert.Less(t, time.Since(start), 1800*time.Millisecond, "the limit, not the limit and the cancellation (6 s)")
	assert.True(t, gate.Occupied())
}

// Nothing listening at the address means no job runs there: the GPU is not held.
func TestAStoppedServerDoesNotKeepTheGPU(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	srv.Close()
	gate := gpugate.New(1)
	c, err := localhttp.New("box", localcfg.Endpoint{Kind: localcfg.KindComfyUI, BaseURL: srv.URL}, credentialtest.New(), t.TempDir())
	require.NoError(t, err)
	c.PollEvery, c.Hold = 10*time.Millisecond, gate.Hold
	ended, cancel := context.WithCancel(t.Context())
	cancel()

	promptqueue.Stop(ended, c, "prompt-1", false)

	assert.False(t, gate.Occupied())
}
