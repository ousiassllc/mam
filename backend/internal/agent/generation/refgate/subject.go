package refgate

import (
	"context"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refimage"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/agent/imagematch"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// SubjectOf is what the planned image is reviewed against, and the supplied photo that takes its place when it is
// rejected. photos are the supplied photos known to show its product (packbuild.Build.ProductPhotos), the replacement
// first. ok is false for an image the gate does not look at: without such a photo, or one that is not about the
// product (the Product Reference, the Keyframe and the start / end frames are).
func SubjectOf(photos []refslot.Photo, kind domain.ReferenceKind, scope decision.Scope) (Subject, refslot.Photo, bool) {
	if len(photos) == 0 || (kind != domain.RefProduct && kind != domain.RefKeyframe && kind != domain.RefEndFrame) {
		return Subject{}, refslot.Photo{}, false
	}
	s := Subject{Scope: scope, Required: kind == domain.RefProduct}
	for _, ph := range photos {
		s.Photos = append(s.Photos, fitted(ph.Input.MimeType, ph.Input.Data))
	}
	return s, photos[0], true
}

// fitted is the image as the decision model is sent it.
func fitted(mimeType string, data []byte) decision.Image {
	mimeType, data = imagematch.Fit(mimeType, data)
	return decision.Image{MimeType: mimeType, Data: data}
}

// Look is the supplied images followed by the Keyframe of a Shot, as the repair router sees them; nil when either
// is missing.
func Look(ctx context.Context, images *refimage.Reader, suppliedIDs []string, refs []domain.Reference) []decision.Image {
	var out []decision.Image
	add := func(r domain.Reference) bool {
		in, ok, err := images.Input(ctx, r)
		if err == nil && ok {
			out = append(out, fitted(in.MimeType, in.Data))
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
