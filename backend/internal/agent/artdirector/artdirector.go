// Package artdirector is the Art Director Agent (spec/spec.md §10): it decides which images the
// Reference Pack of a Shot needs (Character / Product / Location / Style / Lighting References and
// the Keyframe) and writes the English prompt of each. Generating the images is the job of the
// Model Adapter; the Generation Orchestrator runs both.
package artdirector

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/planning"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// Director is the Art Director Agent.
type Director struct{ llm llm.Completer }

// New returns a Director that reasons through c.
func New(c llm.Completer) *Director { return &Director{llm: c} }

// Input is what the Art Director works from (spec/components/overview.md §1: Storyboard output, Assets).
type Input struct {
	Brief    domain.Brief
	Template domain.ProductionTemplate
	Scene    domain.Scene
	Shot     domain.Shot
	World    domain.WorldContext
	// Spec is the Canonical Shot Spec of the Shot when it has one; the references then match it.
	Spec *domain.ShotSpec
	// Photos are the images the client supplied (product photos, character sketches ...), numbered in their captions with the role
	// that is known. The Art Director says per reference whether they are its material (Plan.UseUploaded, Plan.SourceImage).
	Photos []llm.Image
	// Arrange means the product is generated anew from its photo; else the photo itself is the Product Reference.
	Arrange bool
}

// Plan is one image of the Reference Pack to generate.
type Plan struct {
	Kind   domain.ReferenceKind `json:"kind"`
	Name   string               `json:"name"`
	Prompt string               `json:"prompt"`
	// Sheet tells the two images of a Product apart: "" (answered "shape") is the shape and scale sheet, domain.SheetDetail
	// the logo and text detail sheet.
	Sheet string `json:"sheet,omitempty"`
	// UseUploaded means the uploaded images are the material of this reference: the image is made
	// by editing / following them instead of from the prompt alone.
	UseUploaded bool `json:"use_uploaded,omitempty"`
	// SourceImage is the number of the supplied photo that shows the subject best (0: not said).
	SourceImage int `json:"source_image,omitempty"`
}

const system = `You are the Art Director of an AI video production team.
Design the Reference Pack of ONE shot: the still images that fix the look of the shot before the video is generated.

Return ONLY one JSON object:
{"references": [
  {"kind": "character", "name": "name of the character", "prompt": "...", "use_uploaded": false},
  {"kind": "product", "sheet": "shape", "name": "name of the product", "prompt": "...", "use_uploaded": true},
  {"kind": "product", "sheet": "detail", "name": "name of the product", "prompt": "...", "use_uploaded": true},
  {"kind": "location", "name": "name of the place", "prompt": "...", "use_uploaded": false},
  {"kind": "style", "name": "", "prompt": "..."},
  {"kind": "lighting", "name": "", "prompt": "..."},
  {"kind": "keyframe", "name": "", "prompt": "..."}
]}

Rules:
- kind is one of character, product, location, style, lighting, keyframe. Use each kind at most once, except "product": it has two images of the same product, one with "sheet": "shape" and one with "sheet": "detail".
- Include "character" only when a person or character appears, "product" only when a product appears, "location" when the shot has a setting. Always include "style", "lighting" and "keyframe".
- Every prompt is an English image-generation prompt: subject, appearance, composition, lens, lighting, background, level of detail. One paragraph, no lists. Translate names into romaji or their English name.
- character: a character sheet of one person: full-body front view, full-body back view and a row of head close-ups with different facial expressions, the same face, hairstyle and wardrobe in every view, exactly as the world state and the previous references define them.
- product, sheet "shape": a shape and scale sheet: the product alone seen from the front, three-quarter, side, back and top, every view at the same scale on one baseline, accurate shape, proportions and material.
- product, sheet "detail": a logo and text detail sheet of the same product: large, flat, sharp close-ups of the logo, the label and the printed text exactly as given.
- Never mix a character or a product with a place: every character and product image has a plain seamless neutral background, with no room, scenery, furniture or other setting. The place belongs to "location".
- location: the empty setting with no characters and no products, wide view, with time of day and weather.
- style: the overall visual look (palette, grain, contrast) of the video as one representative frame.
- lighting: the light of the shot (direction, softness, colour temperature) on a simple subject.
- keyframe: the first frame of the shot, one single picture (not a sheet or collage): characters, product and setting together, framed as the shot's camera framing says.
- "use_uploaded" is true only when the uploaded images (if any are listed in the input) show that character, product or place, so the reference must reproduce them faithfully; otherwise false.
- Do not invent facts about the product (effects, prices, awards). Do not add text to any image except a product label given in the input: captions, prices, calls to action and PR marks are added in editing.`

// Design returns the images of the Reference Pack in the order kind priority. The Keyframe is always
// included; at most one image per kind, and the two sheets of a Product (the shape one first). An answer that breaks these rules is an error wrapping
// planning.ErrInvalidPlan.
func (d *Director) Design(ctx context.Context, in Input) ([]Plan, error) {
	ans, err := d.ask(ctx, in)
	if err != nil {
		return nil, fmt.Errorf("art director: %w", err)
	}
	type place struct {
		kind  domain.ReferenceKind
		sheet string
	}
	seen := map[place]bool{}
	var plans []Plan
	for i, p := range ans.References {
		p.Prompt, p.Name = textel.StripRequired(strings.TrimSpace(p.Prompt), in.Brief.RequiredTexts), strings.TrimSpace(p.Name)
		if p.Kind != domain.RefProduct || p.Sheet == "shape" {
			p.Sheet = ""
		}
		switch {
		case !p.Kind.Valid() || p.Kind == domain.RefEndFrame: // an end frame is not part of a design: the user asks for it
			return nil, fmt.Errorf("art director: %w", planning.Invalidf("reference %d has the unknown kind %q", i+1, p.Kind))
		case p.Sheet != "" && p.Sheet != domain.SheetDetail:
			return nil, fmt.Errorf("art director: %w", planning.Invalidf("the product reference has the unknown sheet %q", p.Sheet))
		case seen[place{p.Kind, p.Sheet}]:
			return nil, fmt.Errorf("art director: %w", planning.Invalidf("kind %q appears twice", p.Kind))
		case p.Prompt == "":
			return nil, fmt.Errorf("art director: %w", planning.Invalidf("the %s reference has no prompt", p.Kind))
		case textel.HasCJK(p.Prompt):
			return nil, fmt.Errorf("art director: %w", planning.Invalidf("the %s prompt is not English", p.Kind))
		}
		seen[place{p.Kind, p.Sheet}] = true
		p.Prompt = withStandardConstraints(p)
		plans = append(plans, p)
	}
	if seen[place{domain.RefProduct, domain.SheetDetail}] && !seen[place{kind: domain.RefProduct}] {
		return nil, fmt.Errorf("art director: %w", planning.Invalidf("the product has a detail sheet but no shape sheet"))
	}
	if !seen[place{kind: domain.RefKeyframe}] {
		return nil, fmt.Errorf("art director: %w", planning.Invalidf("the Reference Pack has no keyframe"))
	}
	ordered := make([]Plan, 0, len(plans))
	for _, k := range domain.ReferenceKinds() {
		for _, sheet := range []string{"", domain.SheetDetail} {
			for _, p := range plans {
				if p.Kind == k && p.Sheet == sheet {
					ordered = append(ordered, p)
				}
			}
		}
	}
	// Both sheets show one product: the detail sheet takes the name of the shape sheet.
	if i := slices.IndexFunc(ordered, func(p Plan) bool { return p.Sheet == domain.SheetDetail }); i > 0 {
		ordered[i].Name = ordered[i-1].Name
	}
	return ordered, nil
}

// withStandardConstraints adds what every image prompt asks: no drawn text and, for the Keyframe (the first frame of the
// video), room for the overlays.
func withStandardConstraints(p Plan) string {
	out := strings.TrimRight(p.Prompt, ". ") + ". Constraints: " + textel.NoTextDirective
	if p.Kind == domain.RefKeyframe {
		out += "; " + textel.SafeAreaDirective
	}
	return out + "."
}

func userPrompt(in Input) string {
	var b strings.Builder
	b.WriteString("## Creative Brief\n" + planning.BriefText(in.Brief, in.Template))
	fmt.Fprintf(&b, "\n## Scene %d: %s\nLocation: %s / Time: %s\n", in.Scene.OrderIndex+1, in.Scene.Title, in.Scene.Location, in.Scene.Time)
	fmt.Fprintf(&b, "\n## Shot %d\nObjective: %s\nDuration: %s\n", in.Shot.OrderIndex+1, in.Shot.Objective, domain.FormatDuration(in.Shot.Duration))
	if f, ok := in.Shot.Storyboard(); ok {
		fmt.Fprintf(&b, "Storyboard: %s (framing: %s, camera: %s, action: %s)\n", f.Description, f.Framing, f.Camera, f.Action)
	}
	if in.Spec != nil {
		fmt.Fprintf(&b, "\nCanonical Shot Spec (English): objective=%q framing=%q lens=%q lighting mood=%q style=%q\n",
			in.Spec.ShotObjective, in.Spec.Camera.Framing, in.Spec.Camera.Lens, in.Spec.Lighting.Mood, in.Spec.Style)
	}
	if len(in.World.Characters)+len(in.World.Products)+len(in.World.Locations) > 0 {
		b.WriteString("\n## World state\n")
		for _, c := range in.World.Characters {
			fmt.Fprintf(&b, "- character %q: hairstyle=%q wardrobe=%q\n", c.Name, c.Hairstyle, c.Wardrobe)
		}
		for _, p := range in.World.Products {
			fmt.Fprintf(&b, "- product %q: material=%q orientation=%q condition=%q\n", p.Name, p.Material, p.Orientation, p.Condition)
		}
		for _, l := range in.World.Locations {
			fmt.Fprintf(&b, "- location %q: time=%q lighting=%q weather=%q\n", l.Name, l.Time, l.LightingState, l.Weather)
		}
	}
	if len(in.Photos) > 0 {
		fmt.Fprintf(&b, "\n## Uploaded images\n%d image(s) supplied by the client, attached to this request.\n", len(in.Photos))
	}
	return b.String()
}
