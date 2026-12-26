package editmeasure_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/agent/editor/visual"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/editmeasure"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

type takes map[string]string // take ID -> file

func (m takes) GetMany(_ context.Context, ids []string) (map[string]repository.TakeDetail, error) {
	out := map[string]repository.TakeDetail{}
	for _, id := range ids {
		d := repository.TakeDetail{}
		d.FilePath = m[id]
		out[id] = d
	}
	return out, nil
}

func TestClips_MeasuresTheUsedRangeOfEveryClipThatCanBeRead(t *testing.T) {
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	// Still for the first 2 seconds, moving after them.
	take := filepath.Join(t.TempDir(), "take.mp4")
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-y", "-f", "lavfi", "-i", "color=c=gray:s=160x284:r=24:d=2", "-f", "lavfi", "-i", "testsrc2=s=160x284:r=24:d=2", // #nosec G204 -- a test's own arguments
		"-filter_complex", "[0:v][1:v]concat=n=2:v=1[v]", "-map", "[v]", "-pix_fmt", "yuv420p", take).CombinedOutput()
	require.NoError(t, err, string(out))
	clip := func(shot, takeID string, in, out float64) domain.EditClip {
		return domain.EditClip{ShotID: shot, TakeID: takeID, In: in, Out: out}
	}
	tl := domain.EditTimeline{Clips: []domain.EditClip{clip("still", "t", 0, 1.8), clip("moving", "t", 2.2, 4), clip("gone", "none", 0, 1)}}
	path := func(rel string) string { return rel }

	got := editmeasure.Clips(context.Background(), &tools, takes{"t": take}, path, tl)

	require.Len(t, got, 2)
	assert.Less(t, got["still"].Motion, 0.1)
	assert.Greater(t, got["moving"].Motion, 1.0)
	assert.Empty(t, editmeasure.Clips(context.Background(), nil, takes{"t": take}, path, tl), "no ffmpeg: no measure")
}

// A still, letterboxed Take is found by the Editor Judge, and what one Re-edit does about it shows in the rendered video.
func TestClips_TheReeditOfAStillLetterboxedTakeRendersItMovingWithoutBars(t *testing.T) {
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	ctx := context.Background()
	take := filepath.Join(t.TempDir(), "take.mp4")
	// A textured picture that does not move, in a 9:16 frame with black above and below it.
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=s=360x202:r=24:d=0.05", // #nosec G204 -- a test's own arguments
		"-vf", "loop=loop=-1:size=1,trim=duration=3,pad=360:640:0:219", "-pix_fmt", "yuv420p", take).CombinedOutput()
	require.NoError(t, err, string(out))
	in := editor.JudgeInput{
		Brief:    domain.Brief{Duration: "3秒"},
		Timeline: domain.EditTimeline{Clips: []domain.EditClip{{ShotID: "s", TakeID: "t", Kind: domain.ClipMain, In: 0, Out: 3, Transition: domain.Transition{Type: editfx.TransitionCut}}}},
		Shots:    map[string]editor.ShotFacts{"s": {SelectedTakeID: "t", TakeReady: true}},
	}
	measures := func(path string, tl domain.EditTimeline) map[string]editfx.Measure {
		return editmeasure.Clips(ctx, &tools, takes{"t": path}, func(rel string) string { return rel }, tl)
	}
	in.Direction = visual.Direction{Preset: "clean", Measures: measures(take, in.Timeline)}
	judge := editor.NewJudge(nil)
	verdict, findings, err := judge.Judge(ctx, in)
	require.NoError(t, err)
	require.Equal(t, domain.EditorReEdit, verdict)
	require.Len(t, findings, 2, "%+v", findings)

	tl, _, changed, err := judge.Reedit(ctx, in, findings)

	require.NoError(t, err)
	require.True(t, changed)
	rendered := filepath.Join(t.TempDir(), "cut.mp4")
	_, err = tools.Render(ctx, []media.Cut{editplace.MediaCut(tl, 0, take)}, media.RenderOptions{Width: 360, Height: 640, Draft: true}, rendered)
	require.NoError(t, err)
	got := measures(rendered, tl)["s"]
	assert.Equal(t, editfx.Crop{}, got.Bars, "the blurred background fills the frame")
	assert.Greater(t, got.Motion, in.Direction.Measures["s"].Motion)
	in.Timeline = tl
	verdict, findings, err = judge.Judge(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, domain.EditorPass, verdict, "%+v", findings)
}
