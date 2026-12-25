package textel

// minClearScale is how far LayoutClear shrinks the texts for the sake of the picture: they stay readable.
const minClearScale = 0.6

// LayoutClear is Layout for a closing card, whose picture goes between the texts: they are also drawn smaller, down to
// minClearScale, until the band Free leaves is clear pixels high. captionFloor is the top of the caption (h without one).
func LayoutClear(elements []Element, w, h, captionFloor, clear int) (blocks []Block, fits bool) {
	blocks, fits = Layout(elements, w, h, captionFloor)
	safe := SafeArea(w, h)
	floor := min(captionFloor, safe.Bottom)
	for scale := shrinkStep; fits && scale >= minClearScale; scale *= shrinkStep {
		if top, bottom := Free(blocks, captionFloor); bottom-top >= clear {
			break
		}
		smaller, _ := layoutAt(elements, w, h, safe, floor, scale)
		if !inside(smaller, safe.Top, floor) {
			break
		}
		blocks = smaller
	}
	return blocks, fits
}

// Free is the band of the picture the placed blocks leave between those at the top and those at the bottom, above
// floor; a block in the middle leaves the larger part on one side of it.
func Free(blocks []Block, floor int) (top, bottom int) {
	bottom = floor
	for _, b := range blocks {
		switch b.Element.Position {
		case PositionTop:
			top = max(top, b.Bottom)
		case PositionBottom:
			bottom = min(bottom, b.Top)
		}
	}
	for _, b := range blocks {
		if b.Element.Position != PositionMiddle {
			continue
		}
		if b.Top-top >= bottom-b.Bottom {
			bottom = min(bottom, b.Top)
		} else {
			top = max(top, b.Bottom)
		}
	}
	return top, bottom
}
