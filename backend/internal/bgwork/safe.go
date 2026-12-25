package bgwork

import (
	"log/slog"
	"runtime/debug"
	"sync"
)

// RunSafely runs fn and turns a panic in it into a log line with its stack. Use it for work that runs
// on a goroutine of its own, outside the HTTP middleware's and the job queue's recover: a panic there
// would end the whole server (and the running, already paid generation Jobs with it).
func RunSafely(logger *slog.Logger, name string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			logger.Error(name+" panicked", "panic", r, "stack", string(debug.Stack()))
		}
	}()
	fn()
}

// Async returns fn as a callback that runs on a goroutine of g (Group.Go), for a callback that
// must not block its caller.
func Async[T any](g *Group, logger *slog.Logger, name string, fn func(T)) func(T) {
	return func(v T) { g.Go(logger, name, func() { fn(v) }) }
}

// Group runs functions on goroutines of their own (RunSafely) and lets a shutdown or a test wait for them.
// The zero Group is ready to use.
type Group struct {
	mu     sync.Mutex // orders Go against Close: nothing is added once Close waits
	closed bool
	wg     sync.WaitGroup
}

// Go runs fn on a goroutine of its own, like go RunSafely(logger, name, fn). It does nothing after Close.
func (g *Group) Go(logger *slog.Logger, name string, fn func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.closed {
		g.wg.Go(func() { RunSafely(logger, name, fn) })
	}
}

// Wait returns when every function started by Go has returned.
func (g *Group) Wait() { g.wg.Wait() }

// Close makes Go refuse new functions and waits for the started ones. It is safe to call more than once.
func (g *Group) Close() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.wg.Wait()
}
