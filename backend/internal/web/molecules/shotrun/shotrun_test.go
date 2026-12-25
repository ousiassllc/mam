package shotrun_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/web/molecules/shotrun"
)

// A queued Shot reads differently from a running one, and only the waiting badge asks for the card again.
func TestState_TellsAQueuedShotFromARunningOne(t *testing.T) {
	render := func(queued bool) string {
		var b strings.Builder
		require.NoError(t, shotrun.State(domain.Shot{ID: "s", State: domain.ShotGenerating}, queued, "/card", "#shot-s").Render(context.Background(), &b))
		return b.String()
	}

	assert.Contains(t, render(true), "順番待ち")
	assert.Contains(t, render(true), `hx-get="/card"`)
	assert.NotContains(t, render(false), "順番待ち")
	assert.NotContains(t, render(false), "hx-get")
}
