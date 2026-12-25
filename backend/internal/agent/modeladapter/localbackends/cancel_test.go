package localbackends_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
)

// The end of a call (a cancel, a cut-off) stops the job on the server even when the first request to stop it gets no
// answer, or the server is in the middle of a step and only takes a later request (#1301). The job of another client
// is never touched.
func TestACancelledJobIsStoppedEvenWhenTheServerDoesNotTakeTheFirstRequest(t *testing.T) {
	for name, tc := range map[string]struct {
		hang   bool
		ignore int
	}{
		"the jobs route hangs":    {hang: true},
		"the server is in a step": {ignore: 2},
	} {
		t.Run(name, func(t *testing.T) {
			r := startStallRun(t)
			defer close(r.f.Hold)
			b := backend(t, r.f, r.clock)
			b.Client.Unresponsive = 500 * time.Millisecond // the deadline of one request of the cancel
			c, cancel := context.WithCancel(ctx(t))
			done := make(chan error, 1)
			go func() {
				_, err := b.GenerateImage(c, "", modeladapter.ImageRequest{Prompt: "x", AspectRatio: "1:1"})
				done <- err
			}()
			require.Eventually(t, func() bool { return len(r.f.Submitted()) == 2 }, 5*time.Second, time.Millisecond)
			id := r.f.PromptID(1)
			r.f.Lock()
			r.f.Running, r.f.HangJobCancel, r.f.IgnoreCancel = []string{"other-job", id}, tc.hang, tc.ignore
			r.f.Unlock()

			cancel()
			require.Error(t, <-done)

			interrupts := r.f.Interrupts()
			r.f.Lock()
			defer r.f.Unlock()
			assert.Equal(t, []string{"other-job"}, r.f.Running, "the queue no longer holds the job when the call returns")
			for _, body := range interrupts {
				assert.JSONEq(t, `{"prompt_id":"`+id+`"}`, body, "only its own prompt is interrupted")
			}
		})
	}
}
