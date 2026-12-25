package overlay_test

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media"
)

// A fading rich text must not make its cut longer: hard cuts would add up and leave the picture behind the sound.
func TestRender_FadingRichTextsKeepTheLengthOfEveryCut(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	dir := t.TempDir()
	src, dst := filepath.Join(dir, "src.mp4"), filepath.Join(dir, "out.mp4")
	out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "color=c=black:s=320x568:r=24:d=3", "-pix_fmt", "yuv420p", src).CombinedOutput()
	require.NoError(t, err, "%s", out)
	faded := media.Cut{
		Path: src, End: 2, Caption: "字幕", CaptionAnimation: textel.AnimationFade, RichText: true,
		// The second one fades past the end of the cut.
		Texts: []textel.Element{
			{Role: textel.RoleCTA, Text: "CTA", Position: textel.PositionMiddle, Align: textel.AlignCenter, Animation: textel.AnimationSlideUp},
			{Role: textel.RolePrice, Text: "1円", Position: textel.PositionTop, Align: textel.AlignCenter, Start: 1.9, Animation: textel.AnimationFade},
		},
	}

	_, err = media.At(ffmpeg, "ffprobe").Render(context.Background(), []media.Cut{faded, faded, faded}, media.RenderOptions{}, dst)
	require.NoError(t, err)

	got, err := exec.Command("ffprobe", "-v", "error", "-select_streams", "v", "-count_frames", "-show_entries", "stream=nb_read_frames", "-of", "csv=p=0", dst).Output()
	require.NoError(t, err)
	assert.Equal(t, "144\n", string(got), "three cuts of 2 s at 24 fps")
}
