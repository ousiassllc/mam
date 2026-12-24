package shotgen_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/shotgen"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/shottest"
	"github.com/ousiassllc/mam/backend/internal/service"
)

// A Shot whose generate job waits for a worker is told as waiting by get_job and by the Shot view (the card's badge).
func TestGenerateShot_AShotWhoseJobWaitsForAWorkerIsShownAsWaiting(t *testing.T) {
	f := newFixture(t, shottest.Options{})
	ctx := context.Background()
	release := f.Video.Hold()
	defer release()
	shots := []string{f.ShotID}
	for range jobqueue.DefaultWorkers {
		view, err := f.Services.Plans.CreateShot(ctx, f.SceneID, service.ShotForm{Objective: "雨の街を歩く", DurationSeconds: "4"})
		require.NoError(t, err)
		shots = append(shots, view.Shots[len(view.Shots)-1].ID)
	}
	var last shotgen.ShotJobOutput
	for _, id := range shots {
		f.CallOK("generate_shot", map[string]any{"shot_id": id}, &last)
	}

	var st mcpkit.JobStatus
	f.CallOK("get_job", map[string]any{"job_id": last.JobID}, &st)
	assert.Equal(t, mcpkit.JobQueued, st.State)
	assert.Contains(t, st.Message, "順番待ち")
	frag, err := f.Services.Generation.Shot(ctx, last.ShotID)
	require.NoError(t, err)
	assert.True(t, frag.Queued)
}
