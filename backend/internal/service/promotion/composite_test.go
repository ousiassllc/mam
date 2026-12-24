package promotion_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/promotion"
)

func TestATakeComposedOfDraftsIsADraftThatCanBeUpscaled(t *testing.T) {
	tools, err := media.Look()
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	clip := filepath.Join(t.TempDir(), "clip.mp4")
	out, err := exec.Command("ffmpeg", "-f", "lavfi", "-i", "color=size=854x480:rate=24:duration=4", "-pix_fmt", "yuv420p", clip).CombinedOutput()
	require.NoError(t, err, string(out))
	data, err := os.ReadFile(clip)
	require.NoError(t, err)

	a := newApp(t, true, func(d *service.Deps) { d.Media = &tools })
	a.video.file = data
	ctx := context.Background()
	_, err = a.svc.Drafts.SetEnabled(ctx, a.project, true)
	require.NoError(t, err)
	shot := a.generate(t)
	source := shot.Takes[0].ID

	_, err = a.svc.Takes.UsePartial(ctx, a.shot, service.PartialInput{Segments: []domain.TakeSegment{
		{TakeID: source, Start: 0, End: 2}, {TakeID: source, Start: 2, End: 4},
	}})
	require.NoError(t, err)

	after := a.idle(t, len(shot.Takes)+1)
	composed := after.Takes[len(after.Takes)-1]
	assert.Equal(t, "draft", composed.Stage)
	assert.Equal(t, "480p", composed.Resolution)
	require.NotNil(t, composed.Upscale)
	assert.True(t, composed.Upscale.Available, composed.Upscale.Reason)
	assert.False(t, composed.Regenerate.Available, "the composition cannot be generated again")
	_, err = a.svc.Drafts.Promote(ctx, promotion.Request{ShotID: a.shot, Method: draft.MethodUpscale})
	require.NoError(t, err)
	final := a.idle(t, len(after.Takes)+1).Takes[len(after.Takes)]
	assert.Equal(t, composed.ID, final.PromotedFromID, "the composed Take is the one the Shot uses")
}
