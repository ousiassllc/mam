package overlay_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media"
)

// The texts are read from files under the temporary directory: a quote in its path (a user's name) must not end the
// quoted value of the filter option.
func TestRender_TextsFromATemporaryDirectoryWithAQuoteInItsPath(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := filepath.Join(t.TempDir(), "o'brien")
	require.NoError(t, os.Mkdir(dir, 0o700))
	src := filepath.Join(dir, "src.mp4")
	out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=320x568:r=24:d=1", "-pix_fmt", "yuv420p", src).CombinedOutput()
	require.NoError(t, err, "%s", out)
	t.Setenv("TMPDIR", dir)
	for _, richText := range []bool{false, true} {
		cuts := []media.Cut{{Path: src, End: 1, Caption: "字幕", Texts: []textel.Element{{Role: textel.RoleCTA, Text: "CTA", Position: textel.PositionMiddle, Align: textel.AlignCenter}}, RichText: richText}}

		_, err = media.At(ffmpeg, "ffprobe").Render(context.Background(), cuts, media.RenderOptions{}, filepath.Join(dir, "out.mp4"))

		require.NoError(t, err, "rich=%v", richText)
	}
}
