// Package look writes the ffmpeg filters of the Look of a cut: a mild colour grade, a vignette and a soft glow.
package look

import (
	"fmt"
	"math"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
)

// What a strength of 1 applies. The grade is kept mild so that the colour of a product survives it.
const (
	maxContrast   = 0.05  // eq contrast above 1
	maxSaturation = 0.08  // eq saturation above 1
	maxShift      = 0.025 // tone curve: red and blue move apart in the midtones, black and white stay
	// maxVignette is the angle of the vignette filter, well under its default of pi/5: the corners of a tall picture darken
	// quickly. The centre keeps its brightness.
	maxVignette = math.Pi / 8
	maxGlow     = 0.35 // opacity of the screen blend of the glow
	// Only what is brighter than glowFloor glows.
	glowFloor = 0.6
	// The glow is blurred at half the size: the same look in a fraction of the time.
	glowSigma = 6
)

// matrices are the names the scale filter has for the color_space ffprobe reports. BT.470BG goes by bt601: ffmpeg 7 and
// 8.0 do not know it by its own name.
var matrices = map[string]string{"bt709": "bt709", "smpte170m": "smpte170m", "bt470bg": "bt601", "bt2020nc": "bt2020"}

// rgb and yuv are the filters into and out of the RGB pass of a picture of colorSpace. The matrix of the source is named
// both ways and put back on the frames: ffmpeg 4.4 and 6.1 lose it in RGB and shift the colour of the product.
func rgb(colorSpace string) (in, out string) {
	matrix, ok := matrices[colorSpace]
	if !ok {
		// No tag to put back, and ffmpeg 8 and 9 must not keep the one of the RGB pass: a picture laid over it would be
		// written as RGB, which VP9 refuses.
		return ",format=yuv444p,format=gbrp", ",format=yuv420p,setparams=colorspace=unknown"
	}
	return ",format=yuv444p,scale=in_color_matrix=" + matrix + ",format=gbrp",
		",scale=out_color_matrix=" + matrix + ",format=yuv420p,setparams=colorspace=" + colorSpace
}

// Filters is the part of a filter chain (with a leading comma) that applies l to cut i, "" for no look. It takes a
// yuv420p picture of colorSpace (Info.ColorSpace) and leaves one: the colour grade first, then the glow of the graded
// picture, then the vignette.
func Filters(i int, l editfx.Look, colorSpace string) string {
	var out strings.Builder
	if l.Color > 0 {
		fmt.Fprintf(&out, ",eq=contrast=%.4f:saturation=%.4f", 1+maxContrast*l.Color, 1+maxSaturation*l.Color)
	}
	shift := 0.0
	switch l.Tone {
	case editfx.ToneWarm:
		shift = maxShift * l.Color
	case editfx.ToneCool:
		shift = -maxShift * l.Color
	}
	if shift == 0 && l.Glow <= 0 {
		return out.String() + vignette(l.Vignette)
	}
	// The tone curves and the screen blend work on RGB: a screen of the chroma planes would tint the picture.
	// Through yuv444p: swscale (ffmpeg 4.4 and 8.0) blacks out the right edge going from yuv420p to gbrp directly when
	// the width is not a multiple of 16, as 1080 is not.
	in, back := rgb(colorSpace)
	out.WriteString(in)
	if shift != 0 {
		fmt.Fprintf(&out, ",curves=r='0/0 0.5/%.4f 1/1':b='0/0 0.5/%.4f 1/1'", 0.5+shift, 0.5-shift)
	}
	if l.Glow > 0 {
		fmt.Fprintf(&out, ",split[lka%d][lkb%d];[lkb%d]scale=iw/2:ih/2,colorlevels=rimin=%.2f:gimin=%.2f:bimin=%.2f,gblur=sigma=%d,scale=2*iw:2*ih[lkg%d];[lka%d][lkg%d]blend=all_mode=screen:all_opacity=%.4f",
			i, i, i, glowFloor, glowFloor, glowFloor, glowSigma, i, i, i, maxGlow*l.Glow)
	}
	out.WriteString(back)
	return out.String() + vignette(l.Vignette)
}

func vignette(strength float64) string {
	if strength <= 0 {
		return ""
	}
	return fmt.Sprintf(",vignette=angle=%.4f", maxVignette*strength)
}
