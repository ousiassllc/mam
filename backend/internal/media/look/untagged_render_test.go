package look_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/flare"
)

// A picture with no colour tag keeps none after the RGB pass of the glow: ffmpeg 8 and 9 would otherwise tag it as RGB
// once a picture is laid over it, which VP9 refuses. MAM_TEST_FFMPEG names another ffmpeg to try.
func TestRender_TheGlowUnderAnOverlayDoesNotTagAnUntaggedPictureAsRGB(t *testing.T) {
	ffmpeg := os.Getenv("MAM_TEST_FFMPEG")
	if ffmpeg == "" {
		var err error
		if ffmpeg, err = exec.LookPath("ffmpeg"); err != nil {
			t.Skip("ffmpeg is not installed")
		}
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src.mp4"), filepath.Join(dir, "out.webm")
	out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=c=gray:s=320x240:r=24:d=1,format=yuv420p", "-c:v", "libx264", src).CombinedOutput()
	require.NoError(t, err, "%s", out)
	cut := media.Cut{
		Path: src, End: 1, Look: editfx.Look{Glow: 1},
		Overlay: flare.Spec{Overlay: editfx.Overlay{Kind: editfx.OverlayBokeh, Intensity: 1}, Whole: true},
	}

	_, err = media.At(ffmpeg, "ffprobe").Render(context.Background(), []media.Cut{cut}, media.RenderOptions{Codec: media.CodecVP9}, dst)
	require.NoError(t, err)

	tag, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "stream=color_space", "-of", "csv=p=0", dst).Output()
	require.NoError(t, err)
	assert.Equal(t, "unknown\n", string(tag))
}
