package relay_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/relay"
	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui/live"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// A cancelled repair ends as cancelled even when its handler returns no error, and the Shot's cards learn that it is over.
func TestWrap_ACancelledRepairEndsAsCancelled(t *testing.T) {
	var got []generation.Progress
	r := relay.New(func(p generation.Progress) { got = append(got, p) })
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)

	err := r.Wrap(func(ctx context.Context, _ domain.Job) error {
		assert.Equal(t, "s", live.OwnerOf(ctx), "its model calls and GPU waits are the Shot's")
		cancel(jobqueue.ErrCancelled)
		return nil
	})(ctx, domain.Job{Kind: domain.JobRepair, Payload: []byte(`{"shot_id":"s"}`)})

	require.ErrorIs(t, err, jobqueue.ErrCancelled)
	require.Len(t, got, 1)
	assert.Equal(t, generation.ActionRepair, got[0].Action)
	assert.Equal(t, generation.StageFailed, got[0].Stage)
}
