package overlay_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/overlay"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

func look(t *testing.T) media.Tools {
	t.Helper()
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	return tools
}

// makeVideo writes a silent test picture at 24 fps.
func makeVideo(t *testing.T, tools media.Tools, w, h, seconds int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.mp4")
	source := "testsrc=size=" + strconv.Itoa(w) + "x" + strconv.Itoa(h) + ":rate=24:duration=" + strconv.Itoa(seconds)
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-y", "-f", "lavfi", "-i", source, "-c:v", "libx264", "-pix_fmt", "yuv420p", path).CombinedOutput()
	require.NoError(t, err, string(out))
	return path
}

// bottomStrip is the raw picture of the lower third of the frame at the given second: where the
// caption is drawn.
func bottomStrip(t *testing.T, tools media.Tools, path, at string) []byte {
	t.Helper()
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-ss", at, "-i", path, "-frames:v", "1", "-vf", "crop=iw:ih/3:0:2*ih/3,format=gray", "-f", "rawvideo", "-").Output()
	require.NoError(t, err)
	return out
}

func TestRender_CaptionIsDrawnOverTheCutOnly(t *testing.T) {
	tools := look(t)
	src := makeVideo(t, tools, 320, 180, 4)
	plain := filepath.Join(t.TempDir(), "plain.mp4")
	captioned := filepath.Join(t.TempDir(), "captioned.mp4")
	opt := media.RenderOptions{Draft: true}

	_, err := tools.Render(context.Background(), []media.Cut{{Path: src, Start: 0, End: 2}, {Path: src, Start: 0, End: 2}}, opt, plain)
	require.NoError(t, err)
	info, err := tools.Render(context.Background(), []media.Cut{{Path: src, Start: 0, End: 2, Caption: "朝が来た: it's 100% 'ok'"}, {Path: src, Start: 0, End: 2}}, opt, captioned)

	require.NoError(t, err, "the text needs no escaping")
	assert.InDelta(t, 4, info.Duration, 0.2)
	withText := meanAbsDiff(bottomStrip(t, tools, plain, "1"), bottomStrip(t, tools, captioned, "1"))
	without := meanAbsDiff(bottomStrip(t, tools, plain, "3"), bottomStrip(t, tools, captioned, "3"))
	assert.Greater(t, withText, 3*without+0.5, "the first cut carries the caption, the second does not")
}

// meanAbsDiff is the mean absolute difference of two equally long raw gray pictures.
func meanAbsDiff(a, b []byte) float64 {
	sum := 0
	for i := range a {
		sum += max(int(a[i])-int(b[i]), int(b[i])-int(a[i]))
	}
	return float64(sum) / float64(len(a))
}

// grayFrame is the raw picture of the frame at the given second.
func grayFrame(t *testing.T, tools media.Tools, path, at string) []byte {
	t.Helper()
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-ss", at, "-i", path, "-frames:v", "1", "-vf", "format=gray", "-f", "rawvideo", "-").Output()
	require.NoError(t, err)
	return out
}

func TestRender_TextElementsAreDrawnAtTheirPlaceAndTime(t *testing.T) {
	tools := look(t)
	const w, h = 360, 640
	src := makeVideo(t, tools, w, h, 4)
	opt := media.RenderOptions{Draft: true}
	plain := filepath.Join(t.TempDir(), "plain.mp4")
	titled := filepath.Join(t.TempDir(), "titled.mp4")
	_, texts, err := textel.Normalize("", []textel.Element{
		{Role: textel.RolePR, Text: "PR", Align: textel.AlignLeft},
		{Role: textel.RoleProductName, Text: "まくら: it's 100%\n二行目", Position: textel.PositionBottom, Align: textel.AlignRight, Start: 2},
	}, 4)
	require.NoError(t, err)

	_, err = tools.Render(context.Background(), []media.Cut{{Path: src, Start: 0, End: 4}}, opt, plain)
	require.NoError(t, err)
	_, err = tools.Render(context.Background(), []media.Cut{{Path: src, Start: 0, End: 4, Caption: "字幕", Texts: texts}}, opt, titled)
	require.NoError(t, err)

	blocks, _ := textel.Layout(texts, w, h, h)
	diff := func(at string, top, bottom int) float64 {
		a, b := grayFrame(t, tools, plain, at), grayFrame(t, tools, titled, at)
		return meanAbsDiff(a[top*w:bottom*w], b[top*w:bottom*w])
	}
	pr, name := blocks[0], blocks[1]
	assert.Greater(t, diff("1", pr.Top, pr.Bottom), 1.0, "the ASCII element is drawn at the top")
	assert.Less(t, diff("1", name.Top, name.Bottom), 1.0, "the second element has not started")
	assert.Greater(t, diff("3", name.Top, name.Bottom), 3.0, "the Japanese element is drawn once it starts")
	assert.Less(t, diff("3", pr.Bottom+10, name.Top-10), 1.0, "nothing is drawn between the elements")
}

// A font without Japanese glyphs draws every character as the same empty box.
func TestRender_JapaneseCharactersAreNotDrawnAsTheSameBox(t *testing.T) {
	tools := look(t)
	if font, err := overlay.FontOption(runtime.GOOS, os.Getenv("WINDIR"), "あ"); err != nil || font == "" {
		t.Skip("no Japanese font on this machine")
	}
	src := makeVideo(t, tools, 360, 640, 1)
	frame := func(text string) []byte {
		dst := filepath.Join(t.TempDir(), "out.mp4")
		cut := media.Cut{Path: src, End: 1, Texts: []textel.Element{{Role: textel.RolePrice, Text: text, Position: textel.PositionMiddle, Align: textel.AlignCenter}}}
		_, err := tools.Render(context.Background(), []media.Cut{cut}, media.RenderOptions{Draft: true}, dst)
		require.NoError(t, err)
		return grayFrame(t, tools, dst, "0.5")
	}

	assert.Greater(t, meanAbsDiff(frame("あああああ"), frame("ぬぬぬぬぬ")), 0.3)
}
