package media

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media/picture"
)

// grayFrame is the raw gray picture (after the filter vf) of the frame at the given second.
func grayFrame(t *testing.T, tools Tools, path, at, vf string) []byte {
	t.Helper()
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-ss", at, "-i", path, "-frames:v", "1", "-vf", vf+",format=gray", "-f", "rawvideo", "-").Output()
	require.NoError(t, err)
	require.NotEmpty(t, out)
	return out
}

// difference is the mean difference of the pixels of two frames.
func difference(a, b []byte) float64 {
	sum := 0
	for i := range a {
		sum += max(int(a[i])-int(b[i]), int(b[i])-int(a[i]))
	}
	return float64(sum) / float64(len(a))
}

func mean(a []byte) float64 {
	return difference(a, make([]byte, len(a)))
}

func TestRender_APictureOfAnotherShapeFillsTheFrameInDraftAndExport(t *testing.T) {
	tools := lookOrSkip(t)
	square := makeVideo(t, tools, "square.mp4", 240, 240, 24, 1, false)
	for name, opt := range map[string]RenderOptions{"draft": {Width: 180, Height: 320, Draft: true}, "export": {Width: 180, Height: 320}} {
		dst := filepath.Join(t.TempDir(), name+".mp4")

		_, err := tools.Render(context.Background(), []Cut{{Path: square, Start: 0, End: 1}}, opt, dst)

		require.NoError(t, err, name)
		// The square picture covers rows 70..250: above and below it lies the blurred copy, not black.
		assert.Greater(t, mean(grayFrame(t, tools, dst, "0.5", "crop=180:60:0:0")), 40.0, name)
		assert.Greater(t, mean(grayFrame(t, tools, dst, "0.5", "crop=180:60:0:260")), 40.0, name)
	}
}

func TestRender_MotionMovesThePictureAndNotTheTexts(t *testing.T) {
	tools := lookOrSkip(t)
	// A still picture: whatever changes between frames is the camera move.
	src := filepath.Join(t.TempDir(), "still.mp4")
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=360x640:rate=24:duration=1",
		"-vf", "select=eq(n\\,0),loop=loop=47:size=1:start=0,setpts=N/24/TB", "-t", "2", "-c:v", "libx264", "-crf", "12", "-pix_fmt", "yuv420p", src).CombinedOutput()
	require.NoError(t, err, string(out))
	texts := []textel.Element{{Role: textel.RoleCTA, Text: "BUY", Position: textel.PositionBottom, Align: textel.AlignCenter}}
	render := func(name string, m picture.Motion) string {
		dst := filepath.Join(t.TempDir(), name+".mp4")
		_, err := tools.Render(context.Background(), []Cut{{Path: src, Start: 0, End: 2, Texts: texts, Motion: m}}, RenderOptions{}, dst)
		require.NoError(t, err, name)
		return dst
	}
	still := render("still", picture.Motion{})
	const top = "crop=360:200:0:0"
	// The CTA sits above the bottom 35 % of a 9:16 picture.
	textels := "crop=20:10:170:" + strconv.Itoa(textel.SafeArea(360, 640).Bottom-20)

	for _, kind := range []string{picture.PushIn, picture.PullOut, picture.PanLeft, picture.PanRight} {
		moving := render(kind, picture.Motion{Kind: kind, Amount: 0.12})

		assert.Greater(t, difference(grayFrame(t, tools, moving, "0", top), grayFrame(t, tools, moving, "1.9", top)), 4.0, "%s moves", kind)
		assert.Less(t, difference(grayFrame(t, tools, moving, "0", textels), grayFrame(t, tools, moving, "1.9", textels)), 4.0, "%s: the text stays", kind)
		// Smoothstep: the move starts slowly, slower than it runs half way.
		early := difference(grayFrame(t, tools, moving, "0", top), grayFrame(t, tools, moving, "0.125", top))
		middle := difference(grayFrame(t, tools, moving, "0.9375", top), grayFrame(t, tools, moving, "1.0625", top))
		assert.Less(t, early, middle, "%s eases in", kind)
	}
	// A push in starts, and a pull out ends, at the picture without a move.
	push, pull := render("push", picture.Motion{Kind: picture.PushIn, Amount: 0.12}), render("pull", picture.Motion{Kind: picture.PullOut, Amount: 0.12})
	assert.Less(t, difference(grayFrame(t, tools, push, "0", top), grayFrame(t, tools, still, "0", top)), 3.0)
	assert.Less(t, difference(grayFrame(t, tools, pull, "1.958", top), grayFrame(t, tools, still, "1.958", top)), 3.0)
}

func TestRender_EveryTransitionOfTheTimelineIsAnXfadeOfFFmpeg(t *testing.T) {
	tools := lookOrSkip(t)
	help, err := exec.Command(tools.FFmpegPath(), "-hide_banner", "-h", "filter=xfade").Output()
	require.NoError(t, err)
	a := makeVideo(t, tools, "a.mp4", 160, 90, 24, 1, false)
	for _, tr := range editfx.TransitionTypes() {
		t.Run(string(tr), func(t *testing.T) {
			name := tr.XFade()
			// zoomin came with ffmpeg 5.0 and coverleft with 6.1: an older one on a developer's machine does not have them.
			if (name == "zoomin" || name == "coverleft") && !strings.Contains(string(help), " "+name+" ") {
				t.Skip("this ffmpeg has no " + name)
			}
			dst := filepath.Join(t.TempDir(), "v.mp4")

			info, err := tools.Render(context.Background(), []Cut{{Path: a, Start: 0, End: 1}, {Path: a, Start: 0, End: 1, Transition: name, Overlap: 0.25}}, RenderOptions{Draft: true}, dst)

			require.NoError(t, err)
			want := 1.75
			if tr == editfx.TransitionCut {
				want = 2
			}
			assert.InDelta(t, want, info.Duration, 0.05)
		})
	}
}
