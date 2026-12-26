package measure_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/measure"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

// The Editor Judge asks about the ranges the Rough Cut measured: they are answered without reading the file again,
// which the canceled context shows. A file that changed, or another range, is measured anew.
func TestRange_AMeasuredRangeOfAnUnchangedFileIsNotReadAgain(t *testing.T) {
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	take := filepath.Join(t.TempDir(), "take.mp4")
	makeTake := func(source string) {
		out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-y", "-f", "lavfi", "-i", source, "-pix_fmt", "yuv420p", take).CombinedOutput() // #nosec G204 -- a test's own arguments
		require.NoError(t, err, string(out))
	}
	makeTake("color=c=gray:s=160x284:r=24:d=1")
	first, ok := measure.Range(context.Background(), &tools, take, 0, 1)
	require.True(t, ok)
	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	again, ok := measure.Range(canceled, &tools, take, 0, 1)

	require.True(t, ok)
	assert.Equal(t, first, again)
	_, ok = measure.Range(canceled, &tools, take, 0, 0.5)
	assert.False(t, ok, "another range is not the measured one")
	makeTake("testsrc2=s=160x284:r=24:d=1")
	changed, ok := measure.Range(context.Background(), &tools, take, 0, 1)
	require.True(t, ok)
	assert.Greater(t, changed.Motion, first.Motion)
	require.NoError(t, os.Remove(take))
	_, ok = measure.Range(context.Background(), &tools, take, 0, 1)
	assert.False(t, ok, "a file that is gone cannot be measured")
}
