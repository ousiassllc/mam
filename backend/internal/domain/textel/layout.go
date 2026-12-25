package textel

import (
	"math"
	"strings"
)

// Box is a rectangle of the picture in pixels.
type Box struct{ Left, Top, Right, Bottom int }

// SafeArea is the part of a w x h picture that the UI of the delivery platforms does not cover. A
// tall picture (9:16) follows Meta's guidance for Stories and Reels: the top 14 %, the bottom 35 %
// and 6 % of each side are left free. Other shapes keep a 5 % margin on every side.
func SafeArea(w, h int) Box {
	top, bottom, side := 0.05, 0.05, 0.05
	if float64(h) >= 1.5*float64(w) {
		top, bottom, side = 0.14, 0.35, 0.06
	}
	at := func(n int, share float64) int { return int(math.Round(float64(n) * share)) }
	return Box{Left: at(w, side), Top: at(h, top), Right: w - at(w, side), Bottom: h - at(h, bottom)}
}

// Line is one drawn line of an element.
type Line struct {
	Text     string
	Baseline int
}

// Block is an element placed on the picture.
type Block struct {
	Element Element
	// Size is the font size and Pad the margin of the box around a line.
	Size, Pad int
	// Slide is how far below its place a slide_up element starts.
	Slide int
	// Top and Bottom include the room the entrance animation needs.
	Top, Bottom int
	Lines       []Line
}

const (
	minSize = 12
	// shrinkStep is how much smaller the next attempt draws when the elements do not fit.
	shrinkStep = 0.92
	// linePitch is the distance of the baselines in font sizes with a margin of size/6: the boxes of two lines stay
	// apart. A larger margin widens it.
	linePitch = 1.6
)

// metric is the size of a role: the font size is the shorter side of the picture / sizeDivisor, and the margin of the
// box is padShare of the font size.
type metric struct {
	sizeDivisor int
	padShare    float64
}

var metrics = map[Role]metric{
	RolePR:          {24, 1.0 / 8},
	RoleProductName: {11, 1.0 / 6},
	RolePrice:       {12, 1.0 / 4},
	RoleCTA:         {14, 0.4},
	RoleBody:        {18, 1.0 / 6},
}

// Layout places the normalized elements on a w x h picture, nothing below floor (the safe area's
// bottom, or the top of the caption when that is higher). Elements of one position that are shown
// at the same time are stacked in their order. The text is drawn smaller until every block is
// inside the safe area and no two blocks shown together overlap; fits is false when that cannot
// be done at the smallest size.
func Layout(elements []Element, w, h, floor int) (blocks []Block, fits bool) {
	safe := SafeArea(w, h)
	floor = min(floor, safe.Bottom)
	for scale := 1.0; ; scale *= shrinkStep {
		smallest := true
		blocks = make([]Block, len(elements))
		for i, e := range elements {
			size := max(int(float64(min(w, h)/metrics[e.Role].sizeDivisor)*scale), minSize)
			smallest = smallest && size == minSize
			blocks[i] = block(e, size, safe.Right-safe.Left, min(w, h))
		}
		place(blocks, safe, floor)
		if fits = inside(blocks, safe.Top, floor); fits || smallest {
			return blocks, fits
		}
	}
}

// block wraps the lines of the element to width pixels of a picture of shorter side short. Baselines are relative to
// its top.
func block(e Element, size, width, short int) Block {
	b := Block{Element: e, Size: size, Pad: int(float64(size) * metrics[e.Role].padShare)}
	above, below, slide := e.Animation.room(size, short)
	b.Slide = slide
	pitch := int(float64(size)*linePitch) + 2*max(b.Pad-size/6, 0) + 2*above // above: a popping line grows both ways
	// A popping line is wider at its peak.
	advance := float64(size)
	if e.Animation == AnimationPop {
		advance *= PopPeakScale
	}
	runes := max(int(float64(width-2*b.Pad)/advance), 4)
	for line := range strings.SplitSeq(e.Text, "\n") {
		for part := range strings.SplitSeq(Wrap(line, runes), "\n") {
			b.Lines = append(b.Lines, Line{Text: part, Baseline: above + b.Pad + size + len(b.Lines)*pitch})
		}
	}
	b.Bottom = above + len(b.Lines)*pitch + below
	return b
}

// place moves the blocks (tops at 0) to their position.
func place(blocks []Block, safe Box, floor int) {
	offsets := make([]int, len(blocks))
	for _, pos := range Positions() {
		height := 0
		// The bottom stack grows upwards, so it is filled from its last element.
		for n := range blocks {
			i := n
			if pos == PositionBottom {
				i = len(blocks) - 1 - n
			}
			if blocks[i].Element.Position != pos {
				continue
			}
			for j := range blocks {
				done := j < i
				if pos == PositionBottom {
					done = j > i
				}
				if done && blocks[j].Element.Position == pos && together(blocks[i].Element, blocks[j].Element) {
					offsets[i] = max(offsets[i], offsets[j]+blocks[j].Bottom)
				}
			}
			height = max(height, offsets[i]+blocks[i].Bottom)
		}
		for i := range blocks {
			b := &blocks[i]
			if b.Element.Position != pos {
				continue
			}
			var top int
			switch pos {
			case PositionTop:
				top = safe.Top + offsets[i]
			case PositionMiddle:
				top = (safe.Top+safe.Bottom-height)/2 + offsets[i]
			default:
				top = floor - offsets[i] - b.Bottom
			}
			b.Top, b.Bottom = top, top+b.Bottom
			for l := range b.Lines {
				b.Lines[l].Baseline += top
			}
		}
	}
}

// together reports whether the two elements are on screen at the same time.
func together(a, b Element) bool {
	end := func(e Element) float64 {
		if e.Duration == 0 {
			return math.Inf(1)
		}
		return e.Start + e.Duration
	}
	return a.Start < end(b) && b.Start < end(a)
}

func inside(blocks []Block, top, floor int) bool {
	for i, a := range blocks {
		if a.Top < top || a.Bottom > floor {
			return false
		}
		for _, b := range blocks[i+1:] {
			if a.Top < b.Bottom && b.Top < a.Bottom && together(a.Element, b.Element) {
				return false
			}
		}
	}
	return true
}

// Wrap breaks text into lines of at most width characters (a wide character counts as one), at a
// space when there is one in the last half of the line.
func Wrap(text string, width int) string {
	rs := []rune(text)
	var lines []string
	for len(rs) > 0 {
		if len(rs) <= width {
			lines, rs = append(lines, string(rs)), nil
			break
		}
		cut := width
		for j := width; j > width/2; j-- {
			if rs[j] == ' ' {
				cut = j
				break
			}
		}
		lines = append(lines, strings.TrimSpace(string(rs[:cut])))
		rs = []rune(strings.TrimSpace(string(rs[cut:])))
	}
	return strings.Join(lines, "\n")
}
