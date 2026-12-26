package rich

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Style is the look of a label. A colour of zero alpha leaves that part out.
type Style struct {
	Text, Box, Outline, Shadow color.NRGBA
	// OutlineWidth and ShadowOffset are in pixels.
	OutlineWidth, ShadowOffset int
	// Radius is the corner radius of the box as a share of the height of a one-line box (0.5 is a pill).
	Radius float64
	Bold   bool
}

// Line is one line of a label and the y of its baseline on the picture.
type Line struct {
	Text     string
	Baseline int
}

// Label is a piece of text placed on the picture.
type Label struct {
	Lines []Line
	// Size is the font size in pixels and Pad the margin of the box around the text.
	Size, Pad int
	// Align and X place every line: its left edge at X (left), its right edge at X (right), or its centre at X/2.
	Align textel.Align
	X     int
	// OneBox draws one box around all lines; otherwise every line has its own.
	OneBox bool
	Style  Style
}

// ascentShare is the part of the font size above the baseline: a line takes exactly its font size in the box.
const ascentShare = 0.88

// placed is a line with its left edge and its box.
type placed struct {
	Line
	left int
	box  image.Rectangle
}

// Draw renders the label. The image covers only its own surroundings; at is where its top left corner goes on the
// picture. It is even, so that a yuv420p overlay puts it exactly there.
func (f Fonts) Draw(l Label) (img *image.RGBA, at image.Point, err error) {
	var all strings.Builder
	for _, line := range l.Lines {
		all.WriteString(line.Text)
	}
	sf, done, err := f.open(all.String(), l.Style.Bold)
	if err != nil {
		return nil, image.Point{}, err
	}
	defer done()
	face, err := opentype.NewFace(sf, &opentype.FaceOptions{Size: float64(l.Size), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, image.Point{}, err
	}
	lines, boxes := l.place(face)
	var bounds image.Rectangle
	for _, p := range lines {
		bounds = bounds.Union(p.box)
	}
	// Room for the outline, the shadow and the parts of glyphs that leave their line.
	margin := l.Style.OutlineWidth + l.Style.ShadowOffset + l.Size/4
	bounds = bounds.Inset(-margin)
	bounds.Min.X &^= 1
	bounds.Min.Y &^= 1

	img = image.NewRGBA(image.Rectangle{Max: bounds.Size()})
	for _, box := range boxes {
		r := box.Sub(bounds.Min)
		radius := l.Style.Radius * float64(l.Size+2*l.Pad)
		offset := image.Pt(0, max(l.Size/16, 2))
		fill(img, r.Add(offset), radius, faded(l.Style.Shadow, l.Style.Box.A))
		fill(img, r, radius, l.Style.Box)
	}
	mask := image.NewAlpha(img.Bounds())
	drawer := font.Drawer{Dst: mask, Src: image.Opaque, Face: face}
	for _, p := range lines {
		drawer.Dot = fixed.P(p.left-bounds.Min.X, p.Baseline-bounds.Min.Y)
		drawer.DrawString(p.Text)
	}
	outline := dilate(mask, l.Style.OutlineWidth)
	if l.Style.ShadowOffset > 0 {
		paint(img, outline, image.Pt(l.Style.ShadowOffset, l.Style.ShadowOffset), l.Style.Shadow)
	}
	if l.Style.OutlineWidth > 0 {
		paint(img, outline, image.Point{}, l.Style.Outline)
	}
	paint(img, mask, image.Point{}, l.Style.Text)
	return img, bounds.Min, nil
}

// place sets the left edge and the box of every line, and returns the boxes to draw.
func (l Label) place(face font.Face) (lines []placed, boxes []image.Rectangle) {
	ascent := int(math.Round(float64(l.Size) * ascentShare))
	var all image.Rectangle
	for _, line := range l.Lines {
		width := font.MeasureString(face, line.Text).Ceil()
		left := l.X
		switch l.Align {
		case textel.AlignRight:
			left = l.X - width
		case textel.AlignCenter:
			left = (l.X - width) / 2
		}
		top := line.Baseline - ascent
		box := image.Rect(left-l.Pad, top-l.Pad, left+width+l.Pad, top+l.Size+l.Pad)
		lines = append(lines, placed{Line: line, left: left, box: box})
		all = all.Union(box)
		if !l.OneBox {
			boxes = append(boxes, box)
		}
	}
	if l.OneBox {
		boxes = []image.Rectangle{all}
	}
	return lines, boxes
}

// faded is c with its alpha scaled by by/255: a faint box casts a faint shadow.
func faded(c color.NRGBA, by uint8) color.NRGBA {
	c.A = uint8((int(c.A) * int(by) / 255) & 0xff) // at most 255
	return c
}

// fill draws the rounded rectangle r.
func fill(dst *image.RGBA, r image.Rectangle, radius float64, c color.NRGBA) {
	if c.A == 0 {
		return
	}
	w, h := float32(r.Dx()), float32(r.Dy())
	q := min(float32(radius), w/2, h/2)
	// k is how far the control points of a cubic quarter circle are from the corner.
	k := q * (1 - 0.5523)
	z := vector.NewRasterizer(r.Dx(), r.Dy())
	z.MoveTo(q, 0)
	z.LineTo(w-q, 0)
	z.CubeTo(w-k, 0, w, k, w, q)
	z.LineTo(w, h-q)
	z.CubeTo(w, h-k, w-k, h, w-q, h)
	z.LineTo(q, h)
	z.CubeTo(k, h, 0, h-k, 0, h-q)
	z.LineTo(0, q)
	z.CubeTo(0, k, k, 0, q, 0)
	z.ClosePath()
	z.Draw(dst, r, image.NewUniform(c), image.Point{})
}

// paint draws c through mask moved by offset.
func paint(dst *image.RGBA, mask *image.Alpha, offset image.Point, c color.NRGBA) {
	if c.A == 0 {
		return
	}
	draw.DrawMask(dst, dst.Bounds().Add(offset), image.NewUniform(c), image.Point{}, mask, image.Point{}, draw.Over)
}

// dilate is mask grown by radius pixels in every direction.
func dilate(mask *image.Alpha, radius int) *image.Alpha {
	if radius <= 0 {
		return mask
	}
	var disk []image.Point
	for y := -radius; y <= radius; y++ {
		for x := -radius; x <= radius; x++ {
			if x*x+y*y <= radius*radius+radius {
				disk = append(disk, image.Pt(x, y))
			}
		}
	}
	out := image.NewAlpha(mask.Rect)
	for y := range mask.Rect.Dy() {
		for x := range mask.Rect.Dx() {
			a := mask.Pix[y*mask.Stride+x]
			if a == 0 {
				continue
			}
			for _, d := range disk {
				if p := image.Pt(x+d.X, y+d.Y); p.In(out.Rect) {
					i := p.Y*out.Stride + p.X
					out.Pix[i] = max(out.Pix[i], a)
				}
			}
		}
	}
	return out
}
