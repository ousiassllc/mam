package recovery_test

import (
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/recovery"
)

// The app's running check reads how the server stands, which includes Last: Run must not hold its lock around it.
func TestRunWithARunningCheckThatReadsLast(t *testing.T) {
	var r recovery.Restarter
	released, returned := make(chan struct{}), make(chan struct{})

	go func() {
		defer close(returned)
		r.Run(slog.New(slog.DiscardHandler),
			func() bool { r.Last(); return true },
			func() func() { return func() { close(released) } },
			func() error { return nil })
	}()

	for _, done := range []chan struct{}{returned, released} {
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			require.FailNow(t, "the restart is stuck")
		}
	}
	assert.Equal(t, recovery.Succeeded, r.Last().State)
}
