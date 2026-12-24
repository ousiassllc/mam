package refslot

import (
	"context"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refimage"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
)

// Existing is the image a plan reuses; its Asset has no ID when the image is to be generated.
type Existing struct {
	Ref   domain.Reference
	Asset domain.Asset
}

// Resolve says which plans (in the order of the Art Director) reuse an image (Reuse), one Existing per returned plan. In the
// strict mode a supplied photo is not redrawn: when it is the shape sheet of the product and no image exists for the detail sheet
// (the label slot, a pinned one, another supplied photo), the Pack has no detail sheet, since the photo itself shows the label.
func (s Set) Resolve(ctx context.Context, assets refimage.Assets, projectID string, plans []artdirector.Plan) ([]artdirector.Plan, []Existing) {
	var (
		kept  []artdirector.Plan
		found []Existing
		shape string // the asset the shape sheet of the product reuses
	)
	for _, p := range plans {
		var e Existing
		if p.Kind != domain.RefKeyframe || s.fresh {
			if r, a, ok := s.Reuse(ctx, assets, projectID, p); ok {
				e = Existing{Ref: r, Asset: a}
			}
		}
		if p.Kind == domain.RefProduct && p.Sheet == "" {
			shape = e.Asset.ID
		}
		if p.Sheet == domain.SheetDetail && s.Mode == supplied.ModeStrict && slices.Contains(s.IDs, shape) &&
			(e.Asset.ID == "" || e.Asset.ID == shape) {
			continue
		}
		kept, found = append(kept, p), append(found, e)
	}
	return kept, found
}

// KeyframeOrder is the order the references of the plans at indexes go to the Keyframe in. A detail sheet follows its shape
// sheet. With supplied photos the Product goes first, so that a model that takes one reference image holds the package; without
// them the rest of the order stays.
func (s Set) KeyframeOrder(plans []artdirector.Plan, indexes []int) []int {
	if d := slices.IndexFunc(indexes, func(i int) bool { return plans[i].Sheet == domain.SheetDetail }); d >= 0 {
		detail := indexes[d]
		indexes = slices.Delete(indexes, d, d+1)
		shape := slices.IndexFunc(indexes, func(i int) bool { return plans[i].Kind == domain.RefProduct })
		indexes = slices.Insert(indexes, shape+1, detail)
	}
	if len(s.Photos) > 0 {
		isProduct := func(i int) int {
			if plans[i].Kind == domain.RefProduct {
				return 0
			}
			return 1
		}
		slices.SortStableFunc(indexes, func(a, b int) int { return isProduct(a) - isProduct(b) })
	}
	return indexes
}
