package jobqueue

import (
	"context"
	"errors"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// CancelledReason is recorded on a job the user cancelled.
const CancelledReason = "利用者が取り消しました"

// ErrStopped is the cause (context.Cause) of the context of a handler that the shutdown of mam cuts short.
var ErrStopped = errors.New("jobqueue: the queue stopped")

// ErrCancelled is the cause (context.Cause) of the context of a handler whose job was cancelled.
var ErrCancelled = errors.New("jobqueue: the job was cancelled")

// execution is a claimed job: cancel ends the context of its handler, done is closed when the job was settled.
type execution struct {
	ctx    context.Context
	cancel context.CancelCauseFunc
	done   chan struct{}
}

// claimNext claims a job and makes the context of its handler at once, so that Cancel finds every job either queued or with
// its execution.
func (q *Queue) claimNext(ctx context.Context) (domain.Job, *execution, error) {
	q.claimMu.Lock()
	defer q.claimMu.Unlock()
	job, err := q.claim(ctx)
	if err != nil {
		return job, nil, err
	}
	e := &execution{done: make(chan struct{})}
	e.ctx, e.cancel = context.WithCancelCause(ctx)
	q.running[job.ID] = e
	return job, e, nil
}

func (q *Queue) finish(id string, e *execution) {
	e.cancel(nil)
	q.claimMu.Lock()
	delete(q.running, id)
	q.claimMu.Unlock()
	close(e.done)
}

// Cancel ends the queued and running jobs of kind that match accepts, and no other, and returns them. The context of a running
// one is cancelled (cause ErrCancelled) and Cancel waits, as long as ctx lasts, until its handler has returned. A queued one is
// failed at once and its handler runs here with a context that is cancelled already, so that it undoes what queuing it did
// (a Shot it claimed): the handler of a kind that is cancelled MUST do nothing else then.
func (q *Queue) Cancel(ctx context.Context, kind domain.JobKind, match func(payload []byte) bool) ([]domain.Job, error) {
	var out []domain.Job
	for _, status := range []domain.JobStatus{domain.JobQueued, domain.JobRunning} {
		jobs, err := q.repo.ListByStatus(ctx, status)
		if err != nil {
			return out, err
		}
		for _, job := range jobs {
			if job.Kind != kind || !match(job.Payload) {
				continue
			}
			ok, err := q.cancelOne(ctx, job.ID)
			if ok {
				out = append(out, job)
			}
			if err != nil {
				return out, err
			}
		}
	}
	return out, nil
}

// cancelOne cancels the job; false when it has ended already.
func (q *Queue) cancelOne(ctx context.Context, id string) (bool, error) {
	q.claimMu.Lock()
	job, err := q.repo.Get(ctx, id)
	e := q.running[id]
	queued := err == nil && job.Status == domain.JobQueued
	if queued {
		err = q.repo.MarkFailed(ctx, id, CancelledReason)
	}
	q.claimMu.Unlock()
	switch {
	case err != nil:
		return false, err
	case queued:
		q.undo(ctx, job)
		q.changed(id)
		return true, nil
	case job.Status != domain.JobRunning || e == nil:
		return false, nil
	}
	e.cancel(ErrCancelled)
	select {
	case <-e.done:
		return true, nil
	case <-ctx.Done():
		return true, ctx.Err()
	}
}

// undo runs the handler of a job that was cancelled while queued.
func (q *Queue) undo(ctx context.Context, job domain.Job) {
	q.mu.Lock()
	reg, ok := q.handlers[job.Kind]
	q.mu.Unlock()
	if !ok {
		return
	}
	ctx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	cancel(ErrCancelled)
	_ = q.invoke(ctx, reg.handle, job) // it reports the cancellation it was given
}
