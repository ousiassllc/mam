package liveness

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui/live"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/progress"
)

// minStuck is the shortest time a job may stay in one state before it is given up: a vendor reports one state
// (processing) for a whole generation, so it is well over the time one takes.
const minStuck = time.Hour

// reportEvery is how often a job whose state does not change tells the Shot that it is still being waited for.
const reportEvery = 30 * time.Second

// SilentError is the end of a polled job whose vendor gave no usable status for After.
type SilentError struct{ After time.Duration }

func (e *SilentError) Error() string {
	return fmt.Sprintf("no response to the status checks for %s", e.After)
}
func (e *SilentError) Unwrap() error { return context.DeadlineExceeded }

// StuckError is the end of a polled job that stayed in State for After.
type StuckError struct {
	After time.Duration
	State string
}

func (e *StuckError) Error() string {
	return fmt.Sprintf("progress stopped: the job stayed %q for %s", e.State, e.After)
}
func (e *StuckError) Unwrap() error { return context.DeadlineExceeded }

// Watch bounds one call of a vendor: it is cancelled after silent without an answer about the job (for a call that
// does not poll, silent is the time of the whole call), and a polled job is given up after Stuck in one state.
type Watch struct {
	*Entry
	Stuck    time.Duration
	silent   time.Duration
	timer    *time.Timer
	cancel   context.CancelCauseFunc
	polled   atomic.Bool
	reported time.Time
	state    string // the state reported last
}

type watchKey struct{}

// NewWatch returns the context of the call and its Watch; the caller calls Stop when the call is over. The cause of the
// context is a *SilentError when a polled job went silent, context.DeadlineExceeded for any other call that ran out.
func NewWatch(ctx context.Context, silent time.Duration) (context.Context, *Watch) {
	stuck := max(silent, minStuck)
	ctx, cancel := context.WithCancelCause(ctx)
	w := &Watch{Entry: Start(live.OwnerOf(ctx), SourceCloud, stuck, nil), Stuck: stuck, silent: silent, cancel: cancel}
	w.timer = time.AfterFunc(silent, func() {
		if w.polled.Load() {
			cancel(&SilentError{After: silent})
			return
		}
		cancel(context.DeadlineExceeded)
	})
	return context.WithValue(ctx, watchKey{}, w), w
}

// Stop releases the Watch.
func (w *Watch) Stop() {
	w.timer.Stop()
	w.cancel(nil)
	w.End()
}

func watchOf(ctx context.Context) *Watch {
	w, _ := ctx.Value(watchKey{}).(*Watch)
	return w
}

// Seen records the state the vendor reports for the job of ctx, and returns it (switch liveness.Seen(ctx, s) { ... }).
func Seen(ctx context.Context, state string) string {
	if w := watchOf(ctx); w != nil {
		w.Seen(state)
	}
	return state
}

// Poll calls check until it reports done or fails, waiting every between calls. An answer keeps the call of ctx alive;
// a job that stayed in one state for too long fails with an error that wraps timeout and a *StuckError.
func Poll(ctx context.Context, every time.Duration, timeout error, check func(context.Context) (done bool, err error)) error {
	w := watchOf(ctx)
	if w != nil {
		w.polled.Store(true)
	}
	for {
		done, err := check(ctx)
		if err != nil || done {
			return err
		}
		if w != nil {
			if err := w.alive(ctx); err != nil {
				return fmt.Errorf("%w: %w", timeout, err)
			}
		}
		select {
		case <-time.After(every):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// alive takes an answer about a job that is not done: the silence starts over, and the Shot is told when the state
// changed or nothing was told for a while.
func (w *Watch) alive(ctx context.Context) error {
	w.Checked()
	w.timer.Reset(w.silent)
	a := w.Activity()
	if w.Stuck > 0 && time.Duration(a.SinceChangeSeconds)*time.Second >= w.Stuck {
		return &StuckError{After: w.Stuck, State: a.State}
	}
	if a.State != w.state || time.Since(w.reported) >= reportEvery {
		w.state, w.reported = a.State, time.Now()
		progress.Report(ctx, progress.Update{Status: a.Text()})
	}
	return nil
}
