// Package jobqueue runs generation / Judge / Repair work in background goroutines.
//
// Jobs are persisted (table job) before they are run, so after an abnormal
// termination Recover can find the jobs that were in flight and either resume
// them or fail them safely (non-functional.md §2, §3). All state changes go
// through repository.DB.Write, i.e. the single writer.
package jobqueue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// DefaultWorkers is the number of concurrent workers when Options.Workers is zero.
const DefaultWorkers = 4

// DefaultMaxAttempts bounds how often an interrupted resumable job is restarted.
const DefaultMaxAttempts = 3

// claimBackoffMin and claimBackoffMax bound the wait before a worker claims
// again after ClaimNext failed with an error other than "no job".
const (
	claimBackoffMin = 100 * time.Millisecond
	claimBackoffMax = 5 * time.Second
)

// InterruptedReason is recorded on jobs that were running when the app terminated abnormally.
const InterruptedReason = "interrupted by abnormal termination"

// ShutdownReason is recorded on non-resumable jobs that were running when the queue was stopped:
// running them again could charge the vendor twice.
const ShutdownReason = "interrupted by shutdown"

// Handler executes one job. It returns nil on success. When ctx is canceled
// (shutdown) it SHOULD return promptly; a resumable job is then queued again, any other job fails.
type Handler func(ctx context.Context, job domain.Job) error

// Options configures a Queue.
type Options struct {
	Workers     int
	MaxAttempts int
	Logger      *slog.Logger
	// Explain is the common error of a failure the app words itself (a refusal of a service), nil for one it does not know: the queue then
	// asks errmap. May be nil.
	Explain func(error) *apperr.Error
}

type registration struct {
	handle    Handler
	resumable bool
}

// Queue is the in-process background job queue.
type Queue struct {
	repo        *repository.JobRepository
	logger      *slog.Logger
	workers     int
	maxAttempts int
	explain     func(error) *apperr.Error

	// claim and claimBackoff are fields so tests can inject a failing claim and a short backoff.
	claim        func(ctx context.Context) (domain.Job, error)
	claimBackoff time.Duration

	mu       sync.Mutex
	handlers map[domain.JobKind]registration
	onChange func(jobID string)
	started  bool
	// claimMu makes claiming and cancelling exclusive (cancel.go); running are the claimed jobs.
	claimMu sync.Mutex
	running map[string]*execution

	wake   chan struct{}
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// New returns a Queue that persists jobs through repo.
func New(repo *repository.JobRepository, opts Options) *Queue {
	if opts.Workers <= 0 {
		opts.Workers = DefaultWorkers
	}
	if opts.MaxAttempts <= 0 {
		opts.MaxAttempts = DefaultMaxAttempts
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	return &Queue{
		repo:         repo,
		logger:       opts.Logger,
		workers:      opts.Workers,
		maxAttempts:  opts.MaxAttempts,
		explain:      opts.Explain,
		claim:        repo.ClaimNext,
		claimBackoff: claimBackoffMin,
		handlers:     make(map[domain.JobKind]registration),
		running:      make(map[string]*execution),
		wake:         make(chan struct{}, 1),
	}
}

// Register installs the handler for kind. It MUST be called before Start.
//
// resumable tells Recover what to do with a job of this kind found running after
// an abnormal termination: true re-runs it (the handler MUST be idempotent, e.g.
// write outputs atomically and reuse existing rows); false marks it failed so no
// half-done Take/State is continued and no paid API call is repeated silently.
func (q *Queue) Register(kind domain.JobKind, handler Handler, resumable bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.started {
		panic("jobqueue: Register called after Start")
	}
	q.handlers[kind] = registration{handle: handler, resumable: resumable}
}

// Handles reports whether a handler is registered for kind, that is, whether Enqueue accepts it.
func (q *Queue) Handles(kind domain.JobKind) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	_, ok := q.handlers[kind]
	return ok
}

// Enqueue persists a new job and wakes a worker. It fails if no handler is registered for kind.
func (q *Queue) Enqueue(ctx context.Context, kind domain.JobKind, payload any) (domain.Job, error) {
	q.mu.Lock()
	_, ok := q.handlers[kind]
	q.mu.Unlock()
	if !ok {
		return domain.Job{}, fmt.Errorf("jobqueue: no handler registered for %q", kind)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return domain.Job{}, fmt.Errorf("marshal job payload: %w", err)
	}
	job, err := q.repo.Create(ctx, kind, raw)
	if err != nil {
		return domain.Job{}, err
	}
	q.signal()
	q.changed(job.ID)
	return job, nil
}

// Start launches the workers. Jobs already queued (including those resumed by Recover) are picked up.
func (q *Queue) Start(ctx context.Context) {
	q.mu.Lock()
	if q.started {
		q.mu.Unlock()
		return
	}
	q.started = true
	// Stop and the end of the app's context both end the workers with ErrStopped, so that a handler can tell a shutdown apart.
	parent := ctx
	ctx, cancel := context.WithCancelCause(context.WithoutCancel(parent))
	stopAfter := context.AfterFunc(parent, func() { cancel(ErrStopped) })
	q.cancel = func() { stopAfter(); cancel(ErrStopped) }
	q.mu.Unlock()

	for range q.workers {
		q.wg.Go(func() { q.work(ctx) })
	}
	q.signal()
}

// Stop cancels running handlers, waits for the workers to finish and
// returns interrupted resumable jobs to the queue so the next start resumes them.
// Interrupted non-resumable jobs are failed (ShutdownReason).
func (q *Queue) Stop() {
	q.mu.Lock()
	cancel := q.cancel
	q.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	q.wg.Wait()
}

func (q *Queue) signal() {
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

func (q *Queue) work(ctx context.Context) {
	backoff := time.Duration(0)
	for {
		job, e, err := q.claimNext(ctx)
		switch {
		case err == nil:
			backoff = 0
			// Another worker may also have a job waiting: pass the wake-up on.
			q.signal()
			q.changed(job.ID)
			q.run(ctx, e, job)
			q.finish(job.ID, e)
			q.changed(job.ID)
			continue
		case errors.Is(err, repository.ErrNotFound):
			backoff = 0
			select {
			case <-q.wake:
			case <-ctx.Done():
				return
			}
		case ctx.Err() != nil:
			return
		default:
			// A transient error (e.g. a locked database) must not park the worker:
			// queued jobs may remain and nobody would signal again. Retry with a bounded backoff.
			if backoff == 0 {
				backoff = q.claimBackoff
			} else {
				backoff = min(backoff*2, claimBackoffMax)
			}
			q.logger.Error("claim job failed", "err", err, "retry_in", backoff)
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return
			}
		}
	}
}

func (q *Queue) run(ctx context.Context, e *execution, job domain.Job) {
	// Status updates must survive shutdown so that no job stays "running" needlessly.
	settle := context.WithoutCancel(ctx)

	q.mu.Lock()
	reg, ok := q.handlers[job.Kind]
	q.mu.Unlock()
	if !ok {
		q.fail(settle, job, fmt.Sprintf("no handler registered for %q", job.Kind))
		return
	}

	err := q.invoke(e.ctx, reg.handle, job)
	switch {
	case err == nil:
		if err := q.repo.MarkSucceeded(settle, job.ID); err != nil {
			q.logger.Error("mark job succeeded failed", "job_id", job.ID, "err", err)
		}
	case errors.Is(context.Cause(e.ctx), ErrCancelled):
		q.fail(settle, job, CancelledReason)
	case ctx.Err() != nil:
		// Shutting down: whatever the handler returned, it was cut short. A killed subprocess
		// (ffprobe: "signal: killed") does not wrap the context's error, yet is an interruption too.
		if !reg.resumable {
			q.fail(settle, job, ShutdownReason)
			return
		}
		if err := q.repo.Requeue(settle, job.ID); err != nil {
			q.logger.Error("requeue interrupted job failed", "job_id", job.ID, "err", err)
		}
	default:
		q.failWith(settle, job, err)
	}
}

func (q *Queue) invoke(ctx context.Context, handle Handler, job domain.Job) (err error) {
	defer func() {
		if r := recover(); r != nil {
			q.logger.Error("job handler panicked", "job_id", job.ID, "kind", job.Kind, "panic", r, "stack", string(debug.Stack()))
			err = fmt.Errorf("handler panicked: %v", r)
		}
	}()
	return handle(ctx, job)
}
