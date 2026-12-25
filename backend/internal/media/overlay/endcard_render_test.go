package overlay_test

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/overlay"
)

// Renders end cards with real ffmpeg, rich and drawtext. MAM_FRAMES_DIR keeps the last frames as PNG to look at.
func TestRender_EndCardAndRichText(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	tools := media.At(ffmpeg, "ffprobe")
	dir := t.TempDir()
	keep := os.Getenv("MAM_FRAMES_DIR")
	if keep == "" {
		keep = dir
	}
	texts := []textel.Element{
		{Role: textel.RolePR, Text: "PR", Position: textel.PositionTop, Align: textel.AlignLeft},
		{Role: textel.RoleProductName, Text: "ネムーバ", Position: textel.PositionTop, Align: textel.AlignCenter},
		{Role: textel.RolePrice, Text: "1,280円（税込）／7枚入り", Position: textel.PositionBottom, Align: textel.AlignCenter, Start: 0.1, Animation: textel.AnimationPop},
		{Role: textel.RoleCTA, Text: "商品詳細はこちら", Position: textel.PositionBottom, Align: textel.AlignCenter, Start: 0.3, Animation: textel.AnimationSlideUp},
	}
	for _, shape := range []struct {
		name string
		w, h int
	}{{"9x16", 1080, 1920}, {"16x9", 1920, 1080}} {
		// A green picture with a white frame and a blue "product": what of it shows tells where it was put.
		src := filepath.Join(dir, shape.name+".mp4")
		source := fmt.Sprintf("color=c=0x20a040:s=%dx%d:r=24:d=1.5,", shape.w/2, shape.h/2) +
			"drawbox=0:0:iw:ih:white:8,drawbox=iw/4:ih/4:iw/2:ih/2:0x2040ff:fill,drawgrid=w=80:h=80:color=black@0.3"
		out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", source, "-pix_fmt", "yuv420p", src).CombinedOutput()
		require.NoError(t, err, "%s", out)
		for _, richText := range []bool{true, false} {
			name := shape.name + map[bool]string{true: "-rich", false: "-drawtext"}[richText]
			video := filepath.Join(dir, name+".mp4")
			cuts := []media.Cut{{Path: src, End: 1.5, Texts: texts, Caption: "今夜から、朝までぐっすり", CaptionAnimation: textel.AnimationFade, EndCard: true, RichText: richText}}

			_, err = tools.Render(context.Background(), cuts, media.RenderOptions{Width: shape.w, Height: shape.h}, video)

			require.NoError(t, err, name)
			frame := filepath.Join(keep, name+".png")
			out, err = exec.Command(ffmpeg, "-v", "error", "-y", "-ss", "1.2", "-i", video, "-frames:v", "1", frame).CombinedOutput()
			require.NoError(t, err, "%s", out)
			img := pngAt(t, frame)
			area := overlay.PictureArea(overlay.Text{Caption: cuts[0].Caption, Elements: texts, EndCard: true}, shape.w, shape.h)
			top, bottom := greenRows(img, shape.w)
			assert.GreaterOrEqual(t, top, area.Min.Y, "%s: the picture is under no text at the top", name)
			assert.Less(t, bottom, area.Max.Y, "%s: the picture is under neither price nor CTA", name)
			assert.Greater(t, bottom-top, shape.h/5, "%s: the picture is large", name)
		}
	}
}

func pngAt(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	require.NoError(t, err)
	return img
}

// greenish is the green of the source and of its blurred copy behind, which has no sharp white frame.
func greenish(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return g > 2*r && g > b
}

// greenRows are the first and last row of the white frame of the fitted picture.
func greenRows(img image.Image, w int) (top, bottom int) {
	top = -1
	for y := range img.Bounds().Dy() {
		white := 0
		for x := w/2 - 40; x < w/2+40; x++ {
			if r, g, b, _ := img.At(x, y).RGBA(); r > 0xc000 && g > 0xc000 && b > 0xc000 {
				white++
			}
		}
		up, down := max(y-10, 0), min(y+10, img.Bounds().Dy()-1)
		if white > 60 && (greenish(img.At(w/2, up)) || greenish(img.At(w/2, down))) {
			if top < 0 {
				top = y
			}
			bottom = y
		}
	}
	return top, bottom
}
