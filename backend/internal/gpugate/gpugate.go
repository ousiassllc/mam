// Package gpugate arbitrates the one GPU of this PC between local image / video generation and the local LLM servers mam manages
// (spec/architecture/local-models.md §4.12, local-llm.md §10.3).
//
// A generation Enters the gate as soon as it is wanted (queued counts as "in progress"), Acquires a slot before it submits work to
// the server and Leaves when it is over. A call of a managed LLM takes a Lease: it waits while any generation is in progress, and a
// generation is not granted its slot while a Lease is held, so the server is never stopped under a call and never (re)started while a
// generation waits or runs. Block holds every grant back (the bundled ComfyUI is being restarted), Hold while a job that was
// cancelled may still run.
package gpugate

import (
	"cmp"
	"context"
	"slices"
	"sync"
)

// Gate is safe for concurrent use.
type Gate struct {
	mu      sync.Mutex
	limit   int
	tickets []*Ticket // every ticket not yet left
	queue   []*Ticket // those waiting in Acquire, first come first served
	running int
	leases  int
	// leaseWaits counts, by owner, the Lease calls that wait.
	leaseWaits map[string]int
	blocks     int
	holds      []*Hold
	changed    chan struct{} // closed and replaced whenever a waiter may be able to go on
}

// New returns a Gate that lets limit generations run at once (at least 1).
func New(limit int) *Gate {
	return &Gate{limit: max(limit, 1), leaseWaits: map[string]int{}, changed: make(chan struct{})}
}

// Ticket is one generation that is wanted: waiting, then running.
type Ticket struct {
	g       *Gate
	owner   string
	running bool
}

// wakeLocked lets every waiter look again (the caller holds g.mu).
func (g *Gate) wakeLocked() {
	close(g.changed)
	g.changed = make(chan struct{})
}

// wait blocks until ready says so, then runs take, both under the lock. onWait, when not nil, is called once before the first wait.
func (g *Gate) wait(ctx context.Context, onWait func(), ready func() bool, take func()) error {
	for {
		g.mu.Lock()
		if ready() {
			take()
			g.mu.Unlock()
			return nil
		}
		changed := g.changed
		g.mu.Unlock()
		if onWait != nil {
			onWait()
			onWait = nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-changed:
		}
	}
}

// Enter records a generation of owner (a Shot or batch id; "" for none) as in progress. The caller must Leave.
func (g *Gate) Enter(owner string) *Ticket {
	g.mu.Lock()
	defer g.mu.Unlock()
	t := &Ticket{g: g, owner: owner}
	g.tickets = append(g.tickets, t)
	return t
}

// Acquire waits for a slot; onWait is called when it has to wait. When ctx ends first it returns its error, and when a Hold
// failed its error (Leave is still due).
func (t *Ticket) Acquire(ctx context.Context, onWait func()) error {
	g := t.g
	g.mu.Lock()
	g.queue = append(g.queue, t)
	g.mu.Unlock()
	var failed error
	err := g.wait(ctx, onWait,
		func() bool {
			return g.failureLocked() != nil || (g.leases == 0 && g.blocks == 0 && len(g.holds) == 0 && g.running < g.limit && g.queue[0] == t)
		},
		func() {
			if failed = g.failureLocked(); failed != nil {
				g.queue = slices.DeleteFunc(g.queue, func(o *Ticket) bool { return o == t })
				return
			}
			g.queue = g.queue[1:]
			g.running++
			t.running = true
			g.wakeLocked() // the next in line may fit too
		})
	return cmp.Or(err, failed)
}

// Leave ends the generation, whether it got its slot or not.
func (t *Ticket) Leave() {
	g := t.g
	g.mu.Lock()
	defer g.mu.Unlock()
	if t.running {
		g.running--
	}
	is := func(o *Ticket) bool { return o == t }
	g.queue = slices.DeleteFunc(g.queue, is)
	g.tickets = slices.DeleteFunc(g.tickets, is)
	g.wakeLocked()
}

// Occupied reports whether no slot is free right now: a generation that enters now has to wait.
func (g *Gate) Occupied() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.running >= g.limit || g.blocks > 0 || len(g.holds) > 0
}

// Running reports whether a generation of owner holds a slot.
func (g *Gate) Running(owner string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return owner != "" && slices.ContainsFunc(g.tickets, func(t *Ticket) bool { return t.owner == owner && t.running })
}

// Waiting reports whether owner waits for the GPU: a generation of it is queued or a Lease of it waits, and no generation of
// it runs. A nil Gate has none.
func (g *Gate) Waiting(owner string) bool {
	if g == nil || owner == "" {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	waiting := false
	for _, t := range g.tickets {
		if t.owner != owner {
			continue
		}
		if t.running {
			return false
		}
		waiting = true
	}
	if g.leaseWaits[owner] > 0 {
		return true
	}
	// A ticket that was just entered while a slot is free is about to run, not waiting.
	return waiting && (g.running >= g.limit || g.blocks > 0 || len(g.holds) > 0 || g.leases > 0)
}

// Lease waits until no generation is in progress and keeps them from starting until the returned function is called (once).
// onWait is called when it has to wait; meanwhile Waiting(owner) says so.
func (g *Gate) Lease(ctx context.Context, owner string, onWait func()) (release func(), err error) {
	waited := false
	err = g.wait(ctx, func() {
		waited = true
		g.mu.Lock()
		g.leaseWaits[owner]++
		g.mu.Unlock()
		if onWait != nil {
			onWait()
		}
	}, func() bool {
		// A job that may still run keeps the servers off too, until its Hold fails: then nothing says when it ends, and the
		// calls of the LLM go on (the chat tells what to do).
		return len(g.tickets) == 0 && !slices.ContainsFunc(g.holds, func(h *Hold) bool { return h.failure == nil })
	}, func() { g.leases++ })
	if waited {
		g.mu.Lock()
		if g.leaseWaits[owner]--; g.leaseWaits[owner] == 0 {
			delete(g.leaseWaits, owner)
		}
		g.mu.Unlock()
	}
	if err != nil {
		return nil, err
	}
	return sync.OnceFunc(func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.leases--
		g.wakeLocked()
	}), nil
}

// Block keeps every generation from getting a slot until the returned function is called (once).
func (g *Gate) Block() (unblock func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.blocks++
	return sync.OnceFunc(func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.blocks--
		g.wakeLocked()
	})
}

// Hold keeps the GPU from the next generation while the job of an ended call may still run on it.
type Hold struct {
	g       *Gate
	failure error
}

// Hold keeps every generation from getting a slot until Release, or Fail.
func (g *Gate) Hold() *Hold {
	g.mu.Lock()
	defer g.mu.Unlock()
	h := &Hold{g: g}
	g.holds = append(g.holds, h)
	return h
}

// Fail gives up on the end of the job: until Release, a generation that wants the GPU fails with err instead of waiting.
func (h *Hold) Fail(err error) {
	h.g.mu.Lock()
	defer h.g.mu.Unlock()
	h.failure = err
	h.g.wakeLocked()
}

// Release ends the Hold: the job no longer runs.
func (h *Hold) Release() {
	h.g.mu.Lock()
	defer h.g.mu.Unlock()
	h.g.holds = slices.DeleteFunc(h.g.holds, func(o *Hold) bool { return o == h })
	h.g.wakeLocked()
}

func (g *Gate) failureLocked() error {
	for _, h := range g.holds {
		if h.failure != nil {
			return h.failure
		}
	}
	return nil
}

// Default is the GPU of this PC: the app has the Model Adapter and the local LLM share it, and the screens read who waits.
var Default = New(1)
