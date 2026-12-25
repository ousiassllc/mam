package overlay

import "github.com/ousiassllc/mam/backend/internal/domain/textel"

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
// read are written to dir.
func Cut(dir string, i int, t Text, w, h int, _, _ float64) (string, error) {
	return Filters(dir, i, t.Caption, t.Elements, w, h)
}
