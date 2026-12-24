// Package packbuild is the state of one build of a Reference Pack: the planned images, what each became, and the
// Pack and the chat cards made of them.
package packbuild

import (
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refgate"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/modelreg"
	"github.com/ousiassllc/mam/backend/internal/domain/refreview"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Made is one planned image of the Reference Pack once it has been resolved.
type Made struct {
	Plan   artdirector.Plan
	Output modeladapter.ImageOutput
	Asset  domain.Asset
	// Reused is set when the image already exists (a pinned Library image, the image of a World State
	// reference slot, or the supplied photo the quality gate fell back to): nothing is paid or stored for it.
	Reused  bool
	Pinning domain.Reference // the reference kept for a reused image
	Use     *modelreg.Use    // the model, its route and why it was chosen (nil for a reused image)
	Review  *refreview.Review
}

// Build is one build of a Reference Pack. Results has one slot per plan; images made at the same time write
// distinct slots.
type Build struct {
	Ref      repository.ShotRef
	Plans    []artdirector.Plan
	Supplied refslot.Set
	Ratio    string
	Results  []Made
	// Kept is the Pack a frame made alone goes into: such a build plans no product of its own.
	Kept []domain.Reference
}

// New returns a Build with an empty slot per plan.
func New(ref repository.ShotRef, plans []artdirector.Plan, supplied refslot.Set, ratio string) *Build {
	return &Build{Ref: ref, Plans: plans, Supplied: supplied, Ratio: ratio, Results: make([]Made, len(plans))}
}

// ProductPhotos are the supplied photos known to show the product in the image of plan i: the quality gate compares the image
// with them, and the first takes the place of a rejected one. A Product sheet: what the sheets of that product are made from,
// its own first. A Keyframe or frame: the photos of every product. None when no photo is known to show a product.
func (b *Build) ProductPhotos(i int) []refslot.Photo {
	var out []refslot.Photo
	add := func(ph refslot.Photo, ok bool) {
		if ok && !slices.ContainsFunc(out, func(o refslot.Photo) bool { return o.AssetID == ph.AssetID }) {
			out = append(out, ph)
		}
	}
	// Plans are read field by field: the gate rewrites the Prompt of other plans while their images are made.
	target := &b.Plans[i]
	sheet := target.Kind == domain.RefProduct
	if !sheet && target.Kind != domain.RefKeyframe && target.Kind != domain.RefEndFrame {
		return nil // made at the same time as the sheets
	}
	if sheet {
		if add(b.Supplied.Source(target.UseUploaded, target.SourceImage)); out == nil {
			return nil
		}
	}
	planned := false
	for j := range b.Plans {
		p := &b.Plans[j]
		if p.Kind != domain.RefProduct || (sheet && p.Name != target.Name) {
			continue
		}
		planned = true
		// The Results of the other sheets are written while the sheets are made: only a later image reads them.
		if !sheet && b.Results[j].Reused {
			if ph, ok := b.Supplied.Photo(b.Results[j].Asset.ID); ok {
				add(ph, true)
				continue
			}
		}
		add(b.Supplied.Source(p.UseUploaded, p.SourceImage))
	}
	if !planned {
		for _, r := range b.Kept {
			if r.Kind == domain.RefProduct {
				ph, ok := b.Supplied.Photo(r.AssetID)
				if !ok {
					ph, ok = b.Supplied.Photo(r.Source)
				}
				add(ph, ok)
			}
		}
	}
	return out
}

// Pack is the new Reference Pack of the resolved images. A pinned image the Art Director did not plan stays in it.
func (b *Build) Pack() repository.NewReferencePack {
	pack := repository.NewReferencePack{ProjectID: b.Ref.ProjectID, ShotID: b.Ref.Shot.ID}
	for _, r := range b.Results {
		var ref domain.Reference
		if r.Reused {
			ref = r.Pinning
			ref.Review = r.Review
		} else {
			ref = r.Reference()
			pack.Assets = append(pack.Assets, r.Asset)
		}
		if ph, ok := b.Supplied.Source(r.Plan.UseUploaded, r.Plan.SourceImage); ok && r.Plan.Kind == domain.RefProduct {
			ref.Source = ph.AssetID
		}
		pack.References = append(pack.References, ref)
	}
	for _, p := range b.Supplied.Pinned {
		if !slices.ContainsFunc(b.Plans, func(pl artdirector.Plan) bool { return refslot.MatchesPlan(p, pl) }) {
			pack.References = append(pack.References, p)
		}
	}
	return pack
}

// Reference is the Reference of a generated image.
func (r Made) Reference() domain.Reference {
	return domain.Reference{
		Kind: r.Plan.Kind, Name: r.Plan.Name, Sheet: r.Plan.Sheet, AssetID: r.Asset.ID, Prompt: r.Plan.Prompt, Model: r.Output.Model, Use: r.Use, Review: r.Review,
	}
}

// Cards are the chat cards of the images this build generated, and of those the quality gate replaced with a
// supplied photo.
func (b *Build) Cards() []domain.ChatMessage {
	var out []domain.ChatMessage
	for _, r := range b.Results {
		if r.Reused && r.Review == nil {
			continue
		}
		source := "支給写真"
		if !r.Reused {
			source = fmt.Sprintf("%s・%s", r.Output.Model, r.Use.Label())
		}
		out = append(out, domain.ChatMessage{
			Role: domain.RoleAssistant, Kind: domain.KindKeyframe, RefID: r.Asset.ID,
			Content: fmt.Sprintf("%s: %s（%s）%s", b.Ref.Label(), refgate.Label(r.Plan), source, r.Review.Suffix()),
		})
	}
	return out
}
