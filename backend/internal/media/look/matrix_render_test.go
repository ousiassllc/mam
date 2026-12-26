package look_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
)

// The RGB pass of the glow keeps the matrix of the picture (BT.709 of HD, BT.470BG of a video made from a JPEG): a flat
// colour below the glow comes out as it went in, with the same tag. MAM_TEST_FFMPEG names another ffmpeg to try.
func TestRender_TheGlowKeepsTheColourAndTheMatrixOfThePicture(t *testing.T) {
	ffmpeg := os.Getenv("MAM_TEST_FFMPEG")
	if ffmpeg == "" {
		var err error
		if ffmpeg, err = exec.LookPath("ffmpeg"); err != nil {
			t.Skip("ffmpeg is not installed")
		}
	}
	for _, space := range []string{"bt709", "bt470bg"} {
		t.Run(space, func(t *testing.T) {
			dir := t.TempDir()
			src, dst := filepath.Join(dir, "src.mp4"), filepath.Join(dir, "out.mp4")
			out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i",
				"color=c=black:s=1080x64:r=24:d=1,format=yuv420p,geq=lum=86:cb=127:cr=190,setparams=colorspace="+space+":range=tv",
				"-c:v", "libx264", "-qp", "0", "-colorspace", space, src).CombinedOutput()
			require.NoError(t, err, "%s", out)

			_, err = media.At(ffmpeg, "ffprobe").Render(context.Background(), []media.Cut{{Path: src, End: 1, Look: editfx.Look{Glow: 1}}}, media.RenderOptions{}, dst)
			require.NoError(t, err)

			tag, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-show_entries", "stream=color_space", "-of", "csv=p=0", dst).Output()
			require.NoError(t, err)
			assert.Equal(t, space+"\n", string(tag))
			// The planes of one pixel near the right edge: Y, U, V.
			var yuv bytes.Buffer
			cmd := exec.Command(ffmpeg, "-v", "error", "-i", dst, "-vf", "format=yuv444p,crop=1:1:1072:30", "-frames:v", "1", "-f", "rawvideo", "-")
			cmd.Stdout = &yuv
			require.NoError(t, cmd.Run())
			require.Len(t, yuv.Bytes(), 3)
			for i, want := range []int{86, 127, 190} {
				assert.InDelta(t, want, int(yuv.Bytes()[i]), 3, "plane %d", i)
			}
		})
	}
}
