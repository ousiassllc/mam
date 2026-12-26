package overlay_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media"
)

// Laying a picture of the drawn texts over a cut must not turn the video into full range (ffmpeg 8.0 does it for an
// RGBA input). MAM_TEST_FFMPEG names another ffmpeg to try.
func TestRender_RichTextsKeepTheColourRange(t *testing.T) {
	ffmpeg := os.Getenv("MAM_TEST_FFMPEG")
	if ffmpeg == "" {
		var err error
		if ffmpeg, err = exec.LookPath("ffmpeg"); err != nil {
			t.Skip("ffmpeg is not installed")
		}
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src.mp4"), filepath.Join(dir, "out.mp4")
	out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=c=0xd8c8b8:s=320x568:r=24:d=1", "-pix_fmt", "yuv420p", src).CombinedOutput()
	require.NoError(t, err, "%s", out)
	cuts := []media.Cut{{Path: src, End: 1, Caption: "字幕", RichText: true, Texts: []textel.Element{{Role: textel.RoleCTA, Text: "CTA", Position: textel.PositionMiddle, Align: textel.AlignCenter, Animation: textel.AnimationFade}}}}

	_, err = media.At(ffmpeg, "ffprobe").Render(context.Background(), cuts, media.RenderOptions{}, dst)
	require.NoError(t, err)

	got, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "stream=pix_fmt", "-of", "csv=p=0", dst).Output()
	require.NoError(t, err)
	assert.Equal(t, "yuv420p\n", string(got))
}
