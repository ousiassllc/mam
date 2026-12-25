package flare

import (
	"errors"
	"fmt"
	stdimage "image"
	"image/color"
	"image/png"
	"io/fs"
	"math"
	"os"
	"path/filepath"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
)

// The light is drawn at 1/imageScale of the frame and scaled up by ffmpeg: it is soft.
const imageScale = 2

// maxAlpha is the most any pixel of the light covers the picture, at intensity 1: what lies under it stays readable.
const maxAlpha = 0.65

// light is the colour and the opacity (0 to 1 of maxAlpha) of a point of the light.
type light struct {
	r, g, b uint8
	a       float64
}

// spot is a disc or a star of the light, in pixels of the drawn image.
type spot struct{ x, y, radius, strength float64 }

// image writes the PNG of the light of kind on a w x h frame to dir, once, and returns its path. The picture is the
// same every time.
func image(dir string, kind editfx.OverlayKind, w, h int) (string, error) {
	path := filepath.Join(dir, fmt.Sprintf("flare-%s-%dx%d.png", kind, w, h))
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		return path, err
	}
	iw, ih := max(w/imageScale, 2), max(h/imageScale, 2)
	var at func(x, y float64) light
	switch kind {
	case editfx.OverlayLightLeak:
		at = leak(float64(iw), float64(ih))
	case editfx.OverlayBokeh:
		at = bokeh(spots(float64(iw), float64(ih), 26, 0.03, 0.09))
	case editfx.OverlaySparkle:
		at = sparkle(spots(float64(iw), float64(ih), 56, 0.025, 0.065))
	default:
		return "", fmt.Errorf("unknown kind %q", kind)
	}
	img := stdimage.NewNRGBA(stdimage.Rect(0, 0, iw, ih))
	for y := range ih {
		for x := range iw {
			p := at(float64(x), float64(y))
			alpha := min(p.a, 1) * maxAlpha * away(float64(x)/float64(iw), float64(y)/float64(ih))
			img.SetNRGBA(x, y, color.NRGBA{R: p.r, G: p.g, B: p.b, A: uint8(math.Round(alpha * 255))})
		}
	}
	f, err := os.Create(path) // #nosec G304 -- a name of our own in the work directory of the render
	if err != nil {
		return "", err
	}
	err = png.Encode(f, img)
	return path, errors.Join(err, f.Close())
}

// away is 0 in the middle of the frame, where the product is, and rises to 1 toward its edges (x and y from 0 to 1).
func away(x, y float64) float64 {
	return smooth((math.Hypot((x-0.5)/0.5, (y-0.5)/0.5) - 0.45) / 0.45)
}

func smooth(t float64) float64 {
	t = min(max(t, 0), 1)
	return t * t * (3 - 2*t)
}

// leak is warm light coming in from the upper left and, weaker, from the lower right.
func leak(w, h float64) func(x, y float64) light {
	glow := func(x, y, cx, cy, radius float64) float64 {
		d := math.Hypot(x-cx*w, y-cy*h) / (radius * max(w, h))
		return math.Exp(-d * d)
	}
	return func(x, y float64) light {
		a, b := glow(x, y, 0, 0.15, 0.4), 0.7*glow(x, y, 1, 0.8, 0.32)
		mix := b / max(a+b, 1e-9)
		return light{r: 255, g: uint8(170 - 40*mix), b: uint8(90 + 40*mix), a: a + b}
	}
}

// spots are n places spread evenly and always the same (the additive sequence of the plastic number), with radii from
// low to high of the shorter side.
func spots(w, h float64, n int, low, high float64) []spot {
	frac := func(v float64) float64 { return v - math.Floor(v) }
	out := make([]spot, n)
	for i := range out {
		k := float64(i + 1)
		out[i] = spot{
			x:        frac(k*0.7548776662) * w,
			y:        frac(k*0.5698402910) * h,
			radius:   (low + (high-low)*frac(k*0.6180339887)) * min(w, h),
			strength: 0.45 + 0.55*frac(k*0.4142135624),
		}
	}
	return out
}

// bokeh is soft-edged discs of out-of-focus light.
func bokeh(all []spot) func(x, y float64) light {
	return func(x, y float64) light {
		a := 0.0
		for _, s := range all {
			if d := math.Hypot(x-s.x, y-s.y); d < s.radius {
				// A little brighter at the rim, as a lens draws it.
				a += 0.7 * s.strength * (0.75 + 0.25*d/s.radius) * smooth((s.radius-d)/(0.25*s.radius))
			}
		}
		return light{r: 255, g: 240, b: 215, a: a}
	}
}

// sparkle is small four-pointed glints.
func sparkle(all []spot) func(x, y float64) light {
	return func(x, y float64) light {
		a := 0.0
		for _, s := range all {
			dx, dy := math.Abs(x-s.x)/s.radius, math.Abs(y-s.y)/s.radius
			if dx >= 1 || dy >= 1 {
				continue
			}
			core := math.Exp(-14 * (dx*dx + dy*dy))
			rays := max(1-dx, 0)*math.Exp(-60*dy*dy) + max(1-dy, 0)*math.Exp(-60*dx*dx)
			a += 1.4 * s.strength * (core + rays)
		}
		return light{r: 255, g: 255, b: 250, a: a}
	}
}
