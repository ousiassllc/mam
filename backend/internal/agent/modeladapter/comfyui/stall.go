package comfyui

import (
	"context"
	"fmt"
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui/promptqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/progress"
)

// A ComfyUI job is not cut off for taking long, only for showing no sign of progress for Client.Stall (the
// endpoint's timeout): a message of the job's own on the socket (a step of a node, a node starting, the cached
// nodes), so a job that keeps stepping runs as long as it needs. The call's own limit is the ceiling of
// localcfg.Endpoint.CallLimit, which only stops a runaway.
//
// Without a socket (the server has none, or it was lost) no sign arrives, and the limit runs from the last one:
// such a job is held to the timeout as a whole, as every call was before the limit followed progress.

// idle is how long the prompt has shown no sign of progress.
func (t *tracker) idle() time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.now().Sub(t.signed)
}

// lastSign is when the prompt last showed a sign of progress.
func (t *tracker) lastSign() time.Time {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.signed
}

// touch counts now as a sign of progress.
func (t *tracker) touch() {
	t.mu.Lock()
	t.signed = t.now()
	t.mu.Unlock()
	t.activity.Moved("queued")
}

// reportEvery is how often the Shot is told how long the job has run and when it last moved.
const reportEvery = 10 * time.Second

// report tells the Shot how the prompt is doing, so that a job that stopped moving is seen before it is cut off.
func (t *tracker) report() {
	t.mu.Lock()
	due, percent := t.now().Sub(t.reported) >= reportEvery, t.percent
	if due {
		t.reported = t.now()
	}
	t.mu.Unlock()
	if due {
		progress.Report(t.ctx, progress.Update{Percent: percent, Status: t.activity.Activity().Text()})
	}
}

// stalled is the timeout error of a prompt that showed no sign of progress for the endpoint's limit, nil while it has
// (or the endpoint has no limit). A prompt that waits in the server's queue, behind another client's job, shows
// nothing, and is not stalled: it is looked for in the queue only once the limit has run out, so a healthy job costs
// no extra request. When the queue cannot be read (a failed request) it is not known whether the prompt waits, so the
// job is not cut off at once: the next poll looks again, until the queue has been unreadable for the unresponsive limit
// on top of the stall limit.
func (b *Backend) stalled(ctx context.Context, promptID string, t *tracker) error {
	limit := b.Client.Stall
	if limit <= 0 || t.idle() < limit {
		return nil
	}
	qctx, stop := ctx, context.CancelFunc(func() {})
	if b.Client.Unresponsive > 0 {
		qctx, stop = context.WithTimeout(ctx, min(b.Client.Unresponsive, 30*time.Second))
	}
	q, err := promptqueue.Read(qctx, b.Client)
	stop()
	switch {
	case err != nil && (b.Client.Unresponsive <= 0 || t.idle() < limit+b.Client.Unresponsive):
		return nil
	case err == nil && promptqueue.Has(q.Pending, promptID):
		t.touch()
		return nil
	}
	return localcfg.MarkStall(limit, fmt.Errorf("%w after %s without progress: %w", modeladapter.ErrTimeout, limit, context.DeadlineExceeded))
}
