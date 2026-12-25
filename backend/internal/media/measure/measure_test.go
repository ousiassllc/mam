package measure_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/measure"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

// video writes 2 seconds of the lavfi graph.
func video(t *testing.T, tools *media.Tools, graph string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "take.mp4")
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-y", "-f", "lavfi", "-i", graph, "-t", "2", "-pix_fmt", "yuv420p", path).CombinedOutput() // #nosec G204 -- a test's own arguments
	require.NoError(t, err, string(out))
	return path
}

func TestRange(t *testing.T) {
	found, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	tools := &found
	const still, moving = "color=c=gray:s=360x640:r=24", "testsrc2=s=360x640:r=24"
	tests := []struct {
		name, graph  string
		still        bool
		x, y, w, h   float64
		withoutABars bool
	}{
		{name: "a still", graph: still, still: true, withoutABars: true},
		{name: "a moving picture", graph: moving, withoutABars: true},
		{name: "a letterbox", graph: "testsrc2=s=360x202:r=24,pad=360:640:0:219", y: 219.0 / 640, w: 1, h: 202.0 / 640},
		{name: "a pillarbox", graph: "testsrc2=s=270x640:r=24,pad=360:640:45:0", x: 0.125, w: 0.75, h: 1},
		{name: "a bar on one side only", graph: "testsrc2=s=360x540:r=24,pad=360:640:0:100", withoutABars: true},
		{name: "a black scene", graph: "color=c=black:s=360x640:r=24", still: true, withoutABars: true},
		{name: "a dim scene", graph: "color=c=0x1c1c1c:s=360x640:r=24", still: true, withoutABars: true},
		{name: "something lit in the dark", graph: "color=c=white:s=180x200:r=24,pad=360:640:90:220", still: true, withoutABars: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := measure.Range(context.Background(), tools, video(t, tools, tc.graph), 0.5, 2)

			require.True(t, ok)
			if tc.still {
				assert.Less(t, got.Motion, 0.1)
			}
			if tc.name == "a moving picture" {
				assert.Greater(t, got.Motion, 1.0)
			}
			if tc.withoutABars {
				assert.Equal(t, editfx.Crop{}, got.Bars)
				return
			}
			assert.InDelta(t, tc.x, got.Bars.X, 0.006)
			assert.InDelta(t, tc.y, got.Bars.Y, 0.006)
			assert.InDelta(t, tc.w, got.Bars.W, 0.01)
			assert.InDelta(t, tc.h, got.Bars.H, 0.01)
		})
	}
}

func TestRange_AFileFfmpegCannotReadHasNoMeasure(t *testing.T) {
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}

	_, ok := measure.Range(context.Background(), &tools, filepath.Join(t.TempDir(), "gone.mp4"), 0, 2)
	assert.False(t, ok)
	_, ok = measure.Range(context.Background(), nil, "take.mp4", 0, 2)
	assert.False(t, ok, "no ffmpeg")
}
