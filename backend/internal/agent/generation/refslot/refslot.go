// Package refslot is the one place that says which image fills a reference of a Shot and what a supplied photo is: the roles of
// the photos the client supplied, the images that are reused instead of generated (a pinned Library image, a World State slot,
// the supplied product photo of the strict mode) and the images that go to the model with a generation (spec/spec.md §10.2).
package refslot

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refimage"
	"github.com/ousiassllc/mam/backend/internal/agent/imagematch"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
)

// MaxSupplied bounds how many supplied photos (and World State images) go to a model with one reference.
const MaxSupplied = 4

// Store is where the mode is read from and a supplied product photo is registered. *suppliedrepo.Repository implements it.
type Store interface {
	Mode(ctx context.Context, projectID string) (supplied.Mode, error)
	RegisterProduct(ctx context.Context, projectID, branchID string, ref domain.Reference) error
}

// Photo is a supplied photo that can be read.
type Photo struct {
	AssetID string
	// Role says what the photo is known to show ("" when nothing says): today the World State slots that hold it.
	Role  string
	Input modeladapter.Input
}

// Set is what one build of a Reference Pack resolves its references from.
type Set struct {
	Mode supplied.Mode
	// IDs are the image assets of the Creative Brief; Photos are the first MaxSupplied of them that can be read.
	IDs    []string
	Photos []Photo
	// Pinned are the references of the Shot a rebuild keeps: the ones taken from the Reference Library, and its end frame.
	Pinned []domain.Reference
	World  domain.WorldContext
	fresh  bool // Fresh
}

// Load reads the supplied photos of ids and their mode. A Project without supplied photos is not asked for a mode.
func Load(ctx context.Context, store Store, images *refimage.Reader, projectID string, ids []string, shot domain.Shot, world domain.WorldContext) (Set, error) {
	s := Set{Mode: supplied.ModeStrict, IDs: ids, World: world}
	for _, r := range shot.References() {
		if r.LibraryItem != "" || r.Kind == domain.RefEndFrame {
			s.Pinned = append(s.Pinned, r)
		}
	}
	for _, id := range ids {
		if len(s.Photos) == MaxSupplied {
			break
		}
		in, ok, err := images.Input(ctx, domain.Reference{AssetID: id})
		if err != nil {
			return Set{}, err
		}
		if ok {
			s.Photos = append(s.Photos, Photo{AssetID: id, Role: role(id, world), Input: in})
		}
	}
	if len(s.Photos) > 0 {
		mode, err := store.Mode(ctx, projectID)
		if err != nil {
			return Set{}, err
		}
		s.Mode = mode
	}
	return s, nil
}

// Fresh is a rebuild of the references themselves (Repair): a start frame the user took from the Library is not made anew
// either. What the client supplied, the user pinned or assigned to the World State stays in every build.
func (s *Set) Fresh() { s.fresh = true }

// role names the World State slots that hold the asset.
func role(id string, w domain.WorldContext) string {
	var roles []string
	add := func(slot, what, name string) {
		if slot == id {
			roles = append(roles, fmt.Sprintf("%s of %q", what, name))
		}
	}
	for _, c := range w.Characters {
		add(c.FaceReferenceAssetID, "the face", c.Name)
		add(c.BodyReferenceAssetID, "the body", c.Name)
	}
	for _, p := range w.Products {
		add(p.GeometryReferenceAssetID, "the shape of the product", p.Name)
		add(p.LabelReferenceAssetID, "the label of the product", p.Name)
	}
	for _, l := range w.Locations {
		add(l.LayoutReferenceAssetID, "the layout of the location", l.Name)
	}
	return strings.Join(roles, ", ")
}

// Images are the supplied photos as the Art Director sees them, numbered from 1.
func (s Set) Images() []llm.Image {
	var out []llm.Image
	for i, p := range s.Photos {
		caption := fmt.Sprintf("Supplied photo %d", i+1)
		if p.Role != "" {
			caption += " (" + p.Role + ")"
		}
		mime, data := imagematch.Fit(p.Input.MimeType, p.Input.Data)
		out = append(out, llm.Image{MimeType: mime, Data: data, Caption: caption})
	}
	return out
}

// sourcePhoto is the index of the supplied photo the plan names (the first one when it names none), or -1 when there is none.
func (s Set) sourcePhoto(p artdirector.Plan) int { return s.sourceIndex(p.UseUploaded, p.SourceImage) }

func (s Set) sourceIndex(useUploaded bool, sourceImage int) int {
	if !useUploaded || len(s.Photos) == 0 {
		return -1
	}
	if sourceImage >= 1 && sourceImage <= len(s.Photos) {
		return sourceImage - 1
	}
	return 0
}

// Source is the supplied photo a plan with these fields is made from; false when it is not made from one.
func (s Set) Source(useUploaded bool, sourceImage int) (Photo, bool) {
	if i := s.sourceIndex(useUploaded, sourceImage); i >= 0 {
		return s.Photos[i], true
	}
	return Photo{}, false
}

// Photo is the supplied photo with the asset ID.
func (s Set) Photo(assetID string) (Photo, bool) {
	if i := slices.IndexFunc(s.Photos, func(p Photo) bool { return p.AssetID == assetID }); i >= 0 {
		return s.Photos[i], true
	}
	return Photo{}, false
}

// Reuse is the image that already exists for the planned reference, so that it is not generated again. In order: the image pinned
// to the Shot from the Reference Library; the image the World State holds for the named Character (face), Product (geometry for
// the shape sheet, label for the detail sheet) or Location (layout); in the strict mode, the supplied photo of the product (for
// the detail sheet only one the plan names). In the arrange mode a supplied photo held by the World
// State is not reused: the reference is generated from it.
func (s Set) Reuse(ctx context.Context, assets refimage.Assets, projectID string, p artdirector.Plan) (domain.Reference, domain.Asset, bool) {
	for _, r := range s.Pinned {
		if !MatchesPlan(r, p) {
			continue
		}
		if a, err := assets.Get(ctx, projectID, r.AssetID); err == nil {
			return r, a, true
		}
	}
	var held string
	switch p.Kind {
	case domain.RefCharacter:
		if c, ok := s.World.Character(p.Name); ok {
			held = c.FaceReferenceAssetID
		}
	case domain.RefProduct:
		if pr, ok := s.World.Product(p.Name); ok {
			held = pr.GeometryReferenceAssetID
			if p.Sheet == domain.SheetDetail {
				held = pr.LabelReferenceAssetID
			}
		}
	case domain.RefLocation:
		if l, ok := s.World.Location(p.Name); ok {
			held = l.LayoutReferenceAssetID
		}
	}
	if s.Mode == supplied.ModeArrange && p.Kind == domain.RefProduct && slices.Contains(s.IDs, held) {
		held = ""
	}
	named := p.Sheet == "" || (p.SourceImage >= 1 && p.SourceImage <= len(s.Photos))
	if i := s.sourcePhoto(p); held == "" && i >= 0 && named && p.Kind == domain.RefProduct && s.Mode == supplied.ModeStrict {
		held = s.Photos[i].AssetID
	}
	if held == "" {
		return domain.Reference{}, domain.Asset{}, false
	}
	a, err := assets.Get(ctx, projectID, held)
	if err != nil {
		return domain.Reference{}, domain.Asset{}, false
	}
	return domain.Reference{Kind: p.Kind, Name: p.Name, Sheet: p.Sheet, AssetID: a.ID, Prompt: p.Prompt}, a, true
}

// Register puts the supplied photos the strict mode used as Product References into the World State and the Reference Library.
func (s Set) Register(ctx context.Context, store Store, projectID, branchID string, refs []domain.Reference) error {
	if s.Mode != supplied.ModeStrict {
		return nil
	}
	for _, r := range refs {
		if r.Kind == domain.RefProduct && slices.Contains(s.IDs, r.AssetID) {
			if err := store.RegisterProduct(ctx, projectID, branchID, r); err != nil {
				return err
			}
		}
	}
	return nil
}

// Inputs are the images that go to the model for the planned reference: extra (the references the Keyframe is made from), the
// supplied photos when the plan uses them (the one it names first), then what the World State holds for the kind. An image goes
// once.
func (s Set) Inputs(ctx context.Context, images *refimage.Reader, p artdirector.Plan, extra []modeladapter.Input) []modeladapter.Input {
	out := slices.Clone(extra)
	var sent []string
	if first := s.sourcePhoto(p); first >= 0 {
		photos := append([]Photo{s.Photos[first]}, slices.Delete(slices.Clone(s.Photos), first, first+1)...)
		for _, ph := range photos {
			sent = append(sent, ph.AssetID)
			if !slices.ContainsFunc(extra, func(in modeladapter.Input) bool { return bytes.Equal(in.Data, ph.Input.Data) }) {
				out = append(out, ph.Input)
			}
		}
	}
	world := slices.DeleteFunc(refimage.WorldAssetIDs(p.Kind, s.World), func(id string) bool { return slices.Contains(sent, id) })
	return append(out, images.Inputs(ctx, world, MaxSupplied)...)
}

// MatchesPlan reports whether the pinned reference takes the place of the planned image (domain.SameReference: the same kind and,
// sheet and, for Character / Product / Location, the same name).
func MatchesPlan(r domain.Reference, p artdirector.Plan) bool {
	return domain.SameReference(r, domain.Reference{Kind: p.Kind, Name: p.Name, Sheet: p.Sheet})
}
