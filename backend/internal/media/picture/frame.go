package picture

import (
	"fmt"
	"image"
	"math"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
)

// Frame is Fit of the part of the source that crop keeps. A non-empty area lays the picture out for the closing card:
// whole inside area, over its blurred copy that fills the frame.
func Frame(i, srcW, srcH, w, h int, crop editfx.Crop, move string, area image.Rectangle) string {
	cut := ""
	if crop != (editfx.Crop{}) && srcW > 0 && srcH > 0 {
		cw, ch := even(float64(srcW)*crop.W), even(float64(srcH)*crop.H)
		x, y := min(even(float64(srcW)*crop.X), srcW-cw), min(even(float64(srcH)*crop.Y), srcH-ch)
		cut, srcW, srcH = fmt.Sprintf("crop=%d:%d:%d:%d,", cw, ch, x, y), cw, ch
	}
	if area.Empty() || area == image.Rect(0, 0, w, h) {
		return cut + Fit(i, srcW, srcH, w, h, move)
	}
	at := fmt.Sprintf("x=%d+(%d-w)/2:y=%d+(%d-h)/2", area.Min.X, area.Dx(), area.Min.Y, area.Dy())
	return cut + overBlurred(i, w, h, area.Dx()&^1, area.Dy()&^1, move, at)
}

// even is v rounded down to an even number of pixels, at least 2.
func even(v float64) int { return max(int(math.Round(v))&^1, 2) }
