package gencancel_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/service/gencancel"
)

// Cancelling the generation of one Shot ends its job, running or queued, and no other; the handler of a queued one still runs
// (with a cancelled context) to give the Shot back.
func TestCancel_EndsOnlyTheGenerationOfThatShot(t *testing.T) {
	ctx := context.Background()
	repo := repository.NewJobRepository(testdb.Open(t))
	q := jobqueue.New(repo, jobqueue.Options{Workers: 1})
	entered := make(chan string, 8)
	released := make(chan string, 8)
	q.Register(domain.JobGenerate, func(ctx context.Context, job domain.Job) error {
		defer func() { released <- string(job.Payload) }()
		if ctx.Err() == nil {
			entered <- string(job.Payload)
		}
		<-ctx.Done()
		return ctx.Err()
	}, false)
	jobs := map[string]domain.Job{}
	for _, shot := range []string{"a", "b", "c"} {
		job, err := q.Enqueue(ctx, domain.JobGenerate, map[string]string{"shot_id": shot})
		require.NoError(t, err)
		jobs[shot] = job
	}
	q.Start(ctx)
	defer q.Stop()
	<-entered // "a" runs; with one worker "b" and "c" are queued
	c := gencancel.Canceller{Queue: q}

	ids, err := c.Cancel(ctx, "b")
	require.NoError(t, err)
	assert.Equal(t, []string{jobs["b"].ID}, ids)
	assert.JSONEq(t, `{"shot_id":"b"}`, <-released)

	ids, err = c.Cancel(ctx, "a")
	require.NoError(t, err)
	assert.Equal(t, []string{jobs["a"].ID}, ids)
	assert.JSONEq(t, `{"shot_id":"a"}`, <-released, "Cancel returns after the handler has")

	assert.JSONEq(t, `{"shot_id":"c"}`, <-entered, "the other job goes on to run")
	for _, shot := range []string{"a", "b"} {
		job, err := repo.Get(ctx, jobs[shot].ID)
		require.NoError(t, err)
		assert.Equal(t, domain.JobFailed, job.Status)
		assert.Equal(t, jobqueue.CancelledReason, job.Error)
	}

	_, err = c.Cancel(ctx, "a")
	assert.Error(t, err, "nothing left to cancel")
}

// A repair of the Shot is cancelled like its generation.
func TestCancel_EndsTheRepairOfTheShot(t *testing.T) {
	ctx := context.Background()
	q := jobqueue.New(repository.NewJobRepository(testdb.Open(t)), jobqueue.Options{Workers: 1})
	noop := func(context.Context, domain.Job) error { return nil }
	q.Register(domain.JobGenerate, noop, false)
	q.Register(domain.JobRepair, noop, false)
	job, err := q.Enqueue(ctx, domain.JobRepair, map[string]string{"shot_id": "a"})
	require.NoError(t, err)

	ids, err := gencancel.Canceller{Queue: q}.Cancel(ctx, "a")

	require.NoError(t, err)
	assert.Equal(t, []string{job.ID}, ids)
}
