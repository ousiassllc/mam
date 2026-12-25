package wiringtest_test

import (
	"context"
	"database/sql"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/servicetest"
)

// holdLog holds whoever logs message until release is closed.
type holdLog struct {
	slog.Handler
	message string
	held    chan struct{} // closed when the first record with message arrived
	release chan struct{}
	once    *sync.Once
}

func (h holdLog) Handle(_ context.Context, r slog.Record) error {
	if r.Message == h.message {
		h.once.Do(func() { close(h.held) })
		<-h.release
	}
	return nil
}

func (holdLog) Enabled(context.Context, slog.Level) bool { return true }

// TestClose_WaitsForTheFollowUpsOfJobChanges: a job change starts follow-ups that read the database and log. Close
// must not return while one runs: the database and the log file are closed (in a test, their directory removed) next.
func TestClose_WaitsForTheFollowUpsOfJobChanges(t *testing.T) {
	db := testdb.Open(t)
	jobs := jobqueue.New(repository.NewJobRepository(db), jobqueue.Options{})
	log := holdLog{Handler: slog.DiscardHandler, message: "find the project of a generation job failed",
		held: make(chan struct{}), release: make(chan struct{}), once: &sync.Once{}}
	svc := servicetest.New(t, service.Deps{
		DB: db, Jobs: jobs, LLM: silentLLM{}, Frames: noFrames{}, AssetsDir: t.TempDir(), Logger: slog.New(log),
		Models: modeladapter.New(modeladapter.DefaultConfig(), modeladapter.Backends{}),
	})
	release := sync.OnceFunc(func() { close(log.release) })
	t.Cleanup(release)
	// Without the table the follow-up of a generation job fails to find its Project, and logs that.
	require.NoError(t, db.Write(context.Background(), func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `ALTER TABLE generation_launch RENAME TO gone`)
		return err
	}))
	_, err := jobs.Enqueue(context.Background(), domain.JobGenerate, map[string]string{"shot_id": "shot"})
	require.NoError(t, err)
	select {
	case <-log.held:
	case <-time.After(10 * time.Second):
		t.Fatal("the follow-up of the job never ran")
	}

	closed := make(chan struct{})
	go func() {
		svc.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while a follow-up of a job change was still running")
	case <-time.After(100 * time.Millisecond): // a window to see that it does not return: nothing is waited for
	}
	release()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("Close did not return after the follow-up ended")
	}
}
