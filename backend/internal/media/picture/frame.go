package picture

import (
	"fmt"
	"math"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
)

// Frame is Fit of the part of the source that crop keeps. endCard lays the picture out for the closing card.
func Frame(i, srcW, srcH, w, h int, crop editfx.Crop, move string, _ bool) string {
	cut := ""
	if crop != (editfx.Crop{}) && srcW > 0 && srcH > 0 {
		cw, ch := even(float64(srcW)*crop.W), even(float64(srcH)*crop.H)
		x, y := min(even(float64(srcW)*crop.X), srcW-cw), min(even(float64(srcH)*crop.Y), srcH-ch)
		cut, srcW, srcH = fmt.Sprintf("crop=%d:%d:%d:%d,", cw, ch, x, y), cw, ch
	}
	return cut + Fit(i, srcW, srcH, w, h, move)
}

// even is v rounded down to an even number of pixels, at least 2.
func even(v float64) int { return max(int(math.Round(v))&^1, 2) }
