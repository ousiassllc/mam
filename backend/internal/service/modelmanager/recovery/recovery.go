// Package recovery restarts a server that stopped answering, in the background, and remembers how it went.
package recovery

import (
	"log/slog"
	"sync"
	"time"

	"github.com/ousiassllc/mam/backend/internal/bgwork"
)

// The states of a Recovery.
const (
	Restarting = "restarting"
	Succeeded  = "succeeded"
	Failed     = "failed"
)

// Recovery is the latest restart of a server that stopped answering.
type Recovery struct {
	State string    `json:"state"`
	At    time.Time `json:"at"`
	Error string    `json:"error,omitempty"`
}

// Restarter runs one restart at a time. The zero value is ready.
type Restarter struct {
	mu   sync.Mutex
	last *Recovery
}

// Run starts restart in the background and returns at once. hold is called before it returns and the function it gives when the
// restart is over, so that nothing is submitted to the server meanwhile. It does nothing when the server does not run (the next
// call starts it) or a restart is under way.
func (r *Restarter) Run(logger *slog.Logger, running func() bool, hold func() (release func()), restart func() error) {
	if !running() { // outside the lock: asking how the server stands may read Last
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last != nil && r.last.State == Restarting {
		return
	}
	r.last = &Recovery{State: Restarting, At: time.Now().UTC()}
	release := hold()
	go bgwork.RunSafely(logger, "restart a server that stopped answering", func() {
		defer release()
		done := Recovery{State: Failed, Error: "再起動が中断されました"}
		defer func() {
			done.At = time.Now().UTC()
			r.mu.Lock()
			r.last = &done
			r.mu.Unlock()
		}()
		logger.Warn("the server stopped answering: restarting it")
		if err := restart(); err != nil {
			done.Error = err.Error()
			logger.Error("restart after no answer failed", "err", err)
			return
		}
		done = Recovery{State: Succeeded}
	})
}

// Last is a copy of the latest recovery, nil when there was none.
func (r *Restarter) Last() *Recovery {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		return nil
	}
	last := *r.last
	return &last
}
