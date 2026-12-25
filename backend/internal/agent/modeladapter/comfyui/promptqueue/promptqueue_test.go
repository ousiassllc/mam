package promptqueue_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui/promptqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localhttp"
)

// While mam shuts down, a cancellation is sent once and the queue is not waited for, so that it cannot hold up the exit.
func TestCancel_WhileShuttingDownDoesNotWaitForTheQueueToDropThePrompt(t *testing.T) {
	var cancels atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			cancels.Add(1)
			return
		}
		_, _ = w.Write([]byte(`{"queue_running":[[0,"p"]],"queue_pending":[]}`)) // the prompt never goes away
	}))
	defer server.Close()
	client := &localhttp.Client{Name: "c", Base: server.URL, Requests: server.Client(), PollEvery: time.Millisecond}
	ctx, cancel := context.WithCancelCause(context.Background())
	cancel(jobqueue.ErrStopped)

	promptqueue.Cancel(ctx, client, "p")

	assert.Equal(t, int32(1), cancels.Load())
}
