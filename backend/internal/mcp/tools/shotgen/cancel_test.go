package shotgen_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/shotgen"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/shottest"
)

// firstOnly makes the first video at once and holds every later one until its call is cancelled.
type firstOnly struct {
	*shottest.Video
	calls *atomic.Int32
}

func (v firstOnly) GenerateVideo(ctx context.Context, model string, req modeladapter.VideoRequest) (modeladapter.VideoResult, error) {
	if v.calls.Add(1) > 1 {
		<-ctx.Done()
		return modeladapter.VideoResult{}, ctx.Err()
	}
	return v.Video.GenerateVideo(ctx, model, req)
}

// A generation cancelled after it made a Take is cancelled, not succeeded: the Take stays.
func TestCancelShotGeneration_AfterATakeTheJobIsCancelledAndTheTakeStays(t *testing.T) {
	for _, tool := range []string{"generate_shot", "generate_shot_candidates"} {
		t.Run(tool, func(t *testing.T) {
			video := firstOnly{Video: &shottest.Video{}, calls: new(atomic.Int32)}
			backends := modeladapter.Backends{Video: map[domain.ModelName]modeladapter.VideoBackend{}}
			for _, m := range domain.VideoModels() {
				backends.Video[m] = video
			}
			f := newFixture(t, shottest.Options{Verdict: shottest.FailVerdict, Models: modeladapter.New(modeladapter.DefaultConfig(), backends)})
			var out shotgen.ShotJobOutput
			f.CallOK(tool, map[string]any{"shot_id": f.ShotID}, &out)
			// The first Take is judged by a job of its own, which the cancellation leaves alone: until it ended the Shot
			// would be JUDGING after the cancellation, not PLANNING.
			require.Eventually(t, func() bool {
				frag, err := f.Services.Generation.Shot(context.Background(), f.ShotID)
				if err != nil || len(frag.Takes) != 1 || video.calls.Load() < 2 {
					return false
				}
				if _, err := f.Services.Judge.LatestResult(context.Background(), frag.Takes[0].ID); err != nil {
					return false
				}
				var judging int
				err = f.DB.Reader().QueryRow(`SELECT COUNT(*) FROM job WHERE kind = ? AND status IN ('queued', 'running')`, domain.JobJudge).Scan(&judging)
				return err == nil && judging == 0
			}, 30*time.Second, 10*time.Millisecond)

			var cancelled shotgen.CancelOutput
			f.CallOK("cancel_shot_generation", map[string]any{"shot_id": f.ShotID}, &cancelled)

			var st mcpkit.JobStatus
			f.CallOK("get_job", map[string]any{"job_id": out.JobID}, &st)
			assert.Equal(t, mcpkit.JobCancelled, st.State)
			assert.Equal(t, "PLANNING", cancelled.ShotState)
			frag, err := f.Services.Generation.Shot(context.Background(), f.ShotID)
			require.NoError(t, err)
			assert.Len(t, frag.Takes, 1)
		})
	}
}
