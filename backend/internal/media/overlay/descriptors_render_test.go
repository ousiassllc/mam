package overlay_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/flare"
)

// Every picture of a text and of the light is one more source of the graph. Under the open file limit of macOS (256) a
// cut of many clips still renders. MAM_TEST_FFMPEG names another ffmpeg to try.
func TestRender_ManyRichClipsStayUnderTheOpenFileLimit(t *testing.T) {
	ffmpeg := os.Getenv("MAM_TEST_FFMPEG")
	if ffmpeg == "" {
		var err error
		if ffmpeg, err = exec.LookPath("ffmpeg"); err != nil {
			t.Skip("ffmpeg is not installed")
		}
	}
	prlimit, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no shell to lower the limit with")
	}
	dir := t.TempDir()
	src, dst, limited := filepath.Join(dir, "src.mp4"), filepath.Join(dir, "out.mp4"), filepath.Join(dir, "ffmpeg")
	out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=180x320:r=24:d=1", "-pix_fmt", "yuv420p", src).CombinedOutput()
	require.NoError(t, err, "%s", out)
	require.NoError(t, os.WriteFile(limited, []byte("#!"+prlimit+"\nulimit -n 256\nexec "+ffmpeg+" \"$@\"\n"), 0o700))
	cuts := make([]media.Cut, 30)
	for i := range cuts {
		cuts[i] = media.Cut{
			Path: src, End: 1, Caption: "字幕", CaptionAnimation: textel.AnimationPop, RichText: true,
			Texts: []textel.Element{
				{Role: textel.RolePR, Text: "PR", Position: textel.PositionTop, Align: textel.AlignLeft},
				{Role: textel.RolePrice, Text: "1円", Position: textel.PositionMiddle, Align: textel.AlignCenter, Animation: textel.AnimationPop},
			},
			Overlay: flare.Spec{Overlay: editfx.Overlay{Kind: editfx.OverlaySparkle, Intensity: 0.3}, Head: true, Tail: true},
		}
	}

	_, err = media.At(limited, "ffprobe").Render(context.Background(), cuts, media.RenderOptions{Draft: true}, dst)

	require.NoError(t, err)
}
