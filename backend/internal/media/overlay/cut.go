package overlay

import (
	"image"
	"log/slog"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Text is what is written over one cut and how.
type Text struct {
	Caption  string
	Elements []textel.Element
	// CaptionAnimation is how the caption enters ("" at once).
	CaptionAnimation textel.Animation
	// Rich draws the texts as images; EndCard lays them out as the closing card.
	Rich, EndCard bool
}

// Cut is the part of a filter chain that writes t over cut i of seconds at fps on a w x h picture. Files the filters
// read are written to dir. Rich texts that cannot be drawn (no usable font) are written with drawtext.
func Cut(dir string, i int, t Text, w, h int, fps, seconds float64) (string, error) {
	if t.Rich {
		out, err := richFilters(dir, i, t, w, h, fps, seconds, systemFonts())
		if err == nil {
			return out, nil
		}
		slog.Warn("rich text is drawn with drawtext instead", "cut", i+1, "error", err)
	}
	return filters(dir, i, t, w, h)
}

// captionLayout is where the caption of a cut goes. floor is the line the bottom elements stay above (h without a
// caption).
func captionLayout(caption string, w, h int) (size int, wrapped string, floor int) {
	text := strings.TrimSpace(caption)
	if text == "" {
		return 0, "", h
	}
	size, wrapped = layoutCaption(text, w, h)
	return size, wrapped, captionTop(size, wrapped, h)
}

// captionElement is the caption as far as its entrance goes: from the start to the end of the cut.
func captionElement(a textel.Animation) textel.Element { return textel.Element{Animation: a} }

// captionSlide is how far below its place a slide_up caption starts: as far as a text element does.
func captionSlide(a textel.Animation, w, h int) int {
	if a != textel.AnimationSlideUp {
		return 0
	}
	return min(w, h) / 36
}

const (
	// cardShare is the share of the height the texts of an end card try to leave to its picture.
	cardShare = 0.3
	// minAreaDivisor keeps the picture of an end card at least 1/minAreaDivisor of the height, however much is written.
	minAreaDivisor = 6
)

// blocks places the elements of t above floor, the top of its caption.
func blocks(t Text, w, h, floor int) []textel.Block {
	if t.EndCard {
		out, _ := textel.LayoutClear(t.Elements, w, h, floor, int(float64(h)*cardShare))
		return out
	}
	out, _ := textel.Layout(t.Elements, w, h, floor)
	return out
}

// PictureArea is the part of a w x h frame the texts of an end card leave free for its picture: below the texts at the
// top and above those at the bottom and the caption. Without texts it is the whole frame.
func PictureArea(t Text, w, h int) image.Rectangle {
	_, _, floor := captionLayout(t.Caption, w, h)
	top, bottom := textel.Free(blocks(t, w, h, floor), floor)
	if top == 0 && bottom == h {
		return image.Rect(0, 0, w, h)
	}
	gap := h / 100
	if top > 0 {
		top += gap
	}
	if bottom < h {
		bottom -= gap
	}
	if least := h / minAreaDivisor; bottom-top < least {
		top = max((top+bottom-least)/2, 0)
		bottom = top + least
	}
	return image.Rect(0, (top+1)&^1, w, bottom) // yuv420p places a picture on an even row
}
