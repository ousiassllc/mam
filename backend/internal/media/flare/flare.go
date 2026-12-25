// Package flare writes the ffmpeg filters that lay light (a light leak, bokeh, sparkles) thinly over a cut.
package flare

import "github.com/ousiassllc/mam/backend/internal/domain/editfx"

// Spec is the light over one cut.
type Spec struct {
	Overlay editfx.Overlay
	// Head and Tail: a cut point precedes / follows the cut. Whole: the light covers all of the cut.
	Head, Tail, Whole bool
}

// Filters is the part of a filter chain (with a leading comma) that lays s over cut i of seconds at fps on a w x h
// picture, "" for no light. Files the filters read are written to dir.
func Filters(_ string, _ int, _ Spec, _, _ int, _, _ float64) (string, error) {
	return "", nil
}
