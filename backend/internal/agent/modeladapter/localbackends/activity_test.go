package localbackends_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui/live"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyuitest"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/liveness"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
)

// A running call of a local ComfyUI is told as that, never as a cloud call.
func TestTheActivityOfALocalCallIsNotACloudOne(t *testing.T) {
	f := comfyuitest.New(t)
	f.Hold = make(chan struct{})
	e := localcfg.Endpoint{Kind: localcfg.KindComfyUI, BaseURL: f.URL()}
	a := twoEndpoints(t, e, e)
	ctx, cancel := context.WithTimeout(live.WithOwner(t.Context(), "activity-shot"), 20*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- generate(ctx, a, "a", make(chan struct{}, 4)) }()
	require.Eventually(t, func() bool { return f.Count("GET /history/") > 0 }, 10*time.Second, time.Millisecond)

	got := liveness.ByOwner("activity-shot")

	require.NotNil(t, got)
	assert.Equal(t, liveness.SourceComfyUI, got.Source)
	close(f.Hold)
	require.NoError(t, <-done)
}
