package refgate

import (
	"context"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refimage"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// SubjectOf is what the planned image is reviewed against, and the supplied photo that takes its place when it is
// rejected. ok is false for an image the gate does not look at: without supplied photos, or one that is not about
// the product (the Product Reference, the Keyframe and the start / end frames are).
func SubjectOf(set refslot.Set, p artdirector.Plan, scope decision.Scope) (Subject, refslot.Photo, bool) {
	if len(set.Photos) == 0 || (p.Kind != domain.RefProduct && p.Kind != domain.RefKeyframe && p.Kind != domain.RefEndFrame) {
		return Subject{}, refslot.Photo{}, false
	}
	source := set.Photos[0] // the front view, when the images were classified
	if p.SourceImage >= 1 && p.SourceImage <= len(set.Photos) {
		source = set.Photos[p.SourceImage-1]
	}
	s := Subject{Scope: scope, Required: p.Kind == domain.RefProduct}
	for _, ph := range set.Photos {
		s.Photos = append(s.Photos, decision.Image{MimeType: ph.Input.MimeType, Data: ph.Input.Data})
	}
	return s, source, true
}

// Look is the supplied images followed by the Keyframe of a Shot, as the repair router sees them; nil when either
// is missing.
func Look(ctx context.Context, images *refimage.Reader, suppliedIDs []string, refs []domain.Reference) []decision.Image {
	var out []decision.Image
	add := func(r domain.Reference) bool {
		in, ok, err := images.Input(ctx, r)
		if err == nil && ok {
			out = append(out, decision.Image{MimeType: in.MimeType, Data: in.Data})
		}
		return err == nil && ok
	}
	for _, id := range suppliedIDs[:min(len(suppliedIDs), refslot.MaxSupplied-1)] {
		add(domain.Reference{AssetID: id})
	}
	i := slices.IndexFunc(refs, func(r domain.Reference) bool { return r.Kind == domain.RefKeyframe })
	if len(out) == 0 || i < 0 || !add(refs[i]) {
		return nil
	}
	return out
}

var kindLabels = map[domain.ReferenceKind]string{
	domain.RefCharacter: "Character Reference",
	domain.RefProduct:   "Product Reference",
	domain.RefLocation:  "Location Reference",
	domain.RefStyle:     "Style Reference",
	domain.RefLighting:  "Lighting Reference",
	domain.RefKeyframe:  "Keyframe",
	domain.RefEndFrame:  "終了フレーム",
}

// Label names a planned image in the cards of the chat.
func Label(p artdirector.Plan) string {
	label := kindLabels[p.Kind]
	switch {
	case p.Sheet == domain.SheetDetail:
		label += "・ロゴ/文字ディテールシート"
	case p.Kind == domain.RefProduct:
		label += "・形状/尺度シート"
	}
	if p.Name != "" {
		label += "（" + p.Name + "）"
	}
	return label
}
