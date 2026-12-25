package bgwork_test

import (
	"bytes"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/bgwork"
)

func TestGroup_WaitReturnsOnlyAfterEveryStartedFunctionEnded(t *testing.T) {
	var g bgwork.Group
	var done atomic.Int32
	release := make(chan struct{})
	for range 3 {
		g.Go(slog.New(slog.DiscardHandler), "some work", func() {
			<-release
			done.Add(1)
		})
	}
	close(release)
	g.Wait()
	assert.Equal(t, int32(3), done.Load())
}

func TestGroup_CloseWaitsForTheStartedFunctionsAndRefusesNewOnes(t *testing.T) {
	var g bgwork.Group
	var done, late atomic.Bool
	started, release := make(chan struct{}), make(chan struct{})
	g.Go(slog.New(slog.DiscardHandler), "some work", func() {
		close(started)
		<-release
		done.Store(true)
	})
	<-started
	closed := make(chan struct{})
	go func() {
		g.Close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("Close returned while a function was still running")
	case <-time.After(100 * time.Millisecond): // a window to see that it does not return: nothing is waited for
	}
	close(release)
	<-closed
	assert.True(t, done.Load())

	g.Go(slog.New(slog.DiscardHandler), "late work", func() { late.Store(true) })
	g.Close() // would wait for the late function, had it been started
	assert.False(t, late.Load())
}

func TestGroup_APanickingFunctionIsLoggedAndWaitStillReturns(t *testing.T) {
	var g bgwork.Group
	var buf bytes.Buffer
	g.Go(slog.New(slog.NewTextHandler(&buf, nil)), "some work", func() { panic("boom") })
	g.Wait()
	assert.Contains(t, buf.String(), "some work panicked")
}
