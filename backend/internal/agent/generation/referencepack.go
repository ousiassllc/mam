package generation

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/failburst"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/fanout"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/modelroute"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/modelreg"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// madeReference is one planned image of the Reference Pack once it has been resolved.
type madeReference struct {
	plan   artdirector.Plan
	output modeladapter.ImageOutput
	asset  domain.Asset
	// reused is set when the image already exists (a pinned Library image or the image of a
	// World State reference slot): nothing was generated, so nothing is paid or stored.
	reused  bool
	pinning domain.Reference // the reference kept for a reused image
	use     *modelreg.Use    // the model, its route and why it was chosen (nil for a reused image)
}

// packBuild is the state of one buildReferencePack run: the design and what each plan became.
// results has one slot per plan; images made at the same time write distinct slots.
type packBuild struct {
	ref      repository.ShotRef
	plans    []artdirector.Plan
	supplied refslot.Set
	ratio    string
	results  []madeReference
}

// buildReferencePack has the Art Director design the Reference Pack of the Shot and makes the
// images (F-11). Character / Product / Location / Style / Lighting References come first; the
// Keyframe is made last, from those references, so that it shows the same character and product.
// The old Reference Pack is replaced only when every image was made.
func (o *Orchestrator) buildReferencePack(ctx context.Context, ref repository.ShotRef) (Progress, error) {
	in, set, err := o.designInput(ctx, ref)
	if err != nil {
		return Progress{}, err
	}
	plans, err := o.art.Design(ctx, in)
	if err != nil {
		return Progress{}, err
	}
	plans, existing := set.Resolve(ctx, o.assets, ref.ProjectID, plans)
	b := &packBuild{
		ref: ref, plans: plans, supplied: set,
		ratio:   aspectRatio(in.Brief),
		results: make([]madeReference, len(plans)),
	}
	for i, e := range existing {
		if e.Asset.ID != "" {
			b.results[i] = madeReference{plan: plans[i], asset: e.Asset, reused: true, pinning: e.Ref}
		}
	}

	if failed := o.generateImages(ctx, b); len(failed) > 0 {
		o.removeMade(b)
		return Progress{}, errors.Join(failburst.Distinct(failed)...)
	}

	pack := b.assemblePack()
	if err := o.gens.SaveReferencePack(context.WithoutCancel(ctx), pack); err != nil {
		for _, a := range pack.Assets {
			o.files.Remove(a)
		}
		return Progress{}, err
	}
	if err := set.Register(context.WithoutCancel(ctx), o.supplied, ref.ProjectID, ref.Scene.BranchID, pack.References); err != nil {
		o.logger.Warn("supplied product photo not registered", "shot_id", ref.Shot.ID, "err", err) // the Pack is saved and holds the photo
	}
	o.announceKeyframes(ctx, b)
	return Progress{TakesDone: len(plans), TakesTotal: len(plans)}, nil
}

// designInput collects what the Art Director designs the Reference Pack from, and the set its references are resolved from.
func (o *Orchestrator) designInput(ctx context.Context, ref repository.ShotRef) (in artdirector.Input, set refslot.Set, err error) {
	project, err := o.projects.Get(ctx, ref.ProjectID)
	if err != nil {
		return in, set, err
	}
	brief, err := o.projects.GetBrief(ctx, ref.ProjectID)
	if err != nil {
		return in, set, err
	}
	world, err := o.gens.WorldContext(ctx, ref.ProjectID, ref.Scene.BranchID)
	if err != nil {
		return in, set, err
	}
	set, err = refslot.Load(ctx, o.supplied, o.newImages(ref.ProjectID), ref.ProjectID, brief.Assets, ref.Shot, world)
	if err != nil {
		return in, set, err
	}
	in = artdirector.Input{
		Brief: brief, Template: project.ProductionTemplate, Scene: ref.Scene, Shot: ref.Shot, World: world,
		Photos: set.Images(), Arrange: set.Mode == supplied.ModeArrange,
	}
	if spec, ok := ref.Shot.CanonicalSpec(); ok {
		in.Spec = &spec
	}
	return in, set, nil
}

// generateImages makes the images that do not exist yet and returns the errors of those that
// failed. References are made first, at the same time; then the detail sheet of the Product from its shape sheet; then the
// Keyframe with them as input. An image that exists already is not made again but still goes to the images made from it.
func (o *Orchestrator) generateImages(ctx context.Context, b *packBuild) []error {
	var first, details, keyframes, existing []int
	for i, p := range b.plans {
		switch {
		case p.Kind == domain.RefKeyframe:
			keyframes = append(keyframes, i)
		case b.results[i].reused:
			existing = append(existing, i)
		case p.Sheet == domain.SheetDetail:
			details = append(details, i)
		default:
			first = append(first, i)
		}
	}
	shotID := b.ref.Shot.ID
	o.notify(Progress{ShotID: shotID, Action: ActionReferencePack, Stage: StageGenerating, Message: "参照画像を生成しています", TakesTotal: len(b.plans)})
	errs := fanout.Run(o.logger, len(first), func(k int) error { return o.generateOne(ctx, b, first[k], nil) })
	var failed []error
	for _, e := range errs {
		if e != nil {
			failed = append(failed, e)
		}
	}
	if len(failed) > 0 {
		return failed
	}
	made := append(slices.Clone(existing), first...)
	for _, i := range details {
		shape := slices.DeleteFunc(slices.Clone(made), func(j int) bool { return b.plans[j].Kind != domain.RefProduct })
		if err := o.generateOne(ctx, b, i, o.inputsOf(b, shape)); err != nil {
			return []error{err}
		}
		made = append(made, i)
	}
	identity := slices.DeleteFunc(made, func(i int) bool {
		k := b.plans[i].Kind
		return k != domain.RefCharacter && k != domain.RefProduct && k != domain.RefLocation
	})
	inputs := o.inputsOf(b, b.supplied.KeyframeOrder(b.plans, identity))
	o.notify(Progress{ShotID: shotID, Action: ActionReferencePack, Stage: StageGenerating, Message: "Keyframe を生成しています", TakesDone: len(first) + len(details), TakesTotal: len(b.plans)})
	for _, i := range keyframes {
		if err := o.generateOne(ctx, b, i, inputs); err != nil {
			failed = append(failed, err)
		}
	}
	return failed
}

// inputsOf reads the images of the plans at indexes as model inputs; an unreadable one is left out.
func (o *Orchestrator) inputsOf(b *packBuild, indexes []int) []modeladapter.Input {
	var out []modeladapter.Input
	for _, i := range indexes {
		if data, err := o.files.Read(b.results[i].asset); err == nil {
			out = append(out, modeladapter.Input{Data: data, MimeType: b.results[i].asset.MimeType})
		}
	}
	return out
}

// generateOne makes the image of plan i: reserves its estimate, generates it, puts it on the
// ledger and stores the file. extra are further model inputs (the images it is made from).
func (o *Orchestrator) generateOne(ctx context.Context, b *packBuild, i int, extra []modeladapter.Input) error {
	p := b.plans[i]
	projectID, shotID := b.ref.ProjectID, b.ref.Shot.ID
	inputs := b.supplied.Inputs(ctx, o.newImages(projectID), p, extra)
	purpose := refslot.Purpose(p.Kind, len(inputs) > 0)
	env := o.routes()
	pick, err := env.Image(purpose)
	if err != nil {
		return fmt.Errorf("%s: %w", p.Kind, err)
	}
	// The estimate is held until the image is on the ledger, so images that run at the same time
	// (here and in other jobs) cannot together pass the budget ceilings.
	release, ok, err := o.gens.Reserve(ctx, projectID, shotID, modelroute.EstimateImage(env.Config, pick.Route))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s: %w", p.Kind, ErrBudgetExceeded)
	}
	defer release()
	local, _, _ := env.Config.LocalModel(pick.Route.Primary.Model) // no workflow for a cloud model
	out, err := o.adapter.GenerateImageVia(ctx, pick.Route, purpose, refslot.Request(p, local.Workflow, b.ratio, inputs))
	if err != nil {
		return fmt.Errorf("%s: %w", p.Kind, err)
	}
	// The provider has charged for the image: the ledger gets it before a later failure (this
	// image's file, a sibling image, the Keyframe or the Pack) can lose it.
	o.recordPaid(ctx, projectID, shotID, out.Model, out.EstimatedCost, out.ActualCost)
	asset, err := o.files.Write(projectID, domain.AssetReference, out.MimeType, out.Data)
	if err != nil {
		return err
	}
	use := pick.Use(env.Config, out.Model, "image", out.FellBack)
	b.results[i] = madeReference{plan: p, output: out, asset: asset, use: &use}
	return nil
}

// removeMade deletes the files of the images this run generated (a reused image is not ours).
func (o *Orchestrator) removeMade(b *packBuild) {
	for _, r := range b.results {
		if r.asset.ID != "" && !r.reused {
			o.files.Remove(r.asset)
		}
	}
}

// assemblePack builds the new Reference Pack from the resolved images. A pinned image the Art
// Director did not plan stays in the Pack.
func (b *packBuild) assemblePack() repository.NewReferencePack {
	pack := repository.NewReferencePack{ProjectID: b.ref.ProjectID, ShotID: b.ref.Shot.ID}
	for _, r := range b.results {
		if r.reused {
			pack.References = append(pack.References, r.pinning)
			continue
		}
		pack.References = append(pack.References, domain.Reference{
			Kind: r.plan.Kind, Name: r.plan.Name, Sheet: r.plan.Sheet, AssetID: r.asset.ID, Prompt: r.plan.Prompt, Model: r.output.Model, Use: r.use,
		})
		pack.Assets = append(pack.Assets, r.asset)
	}
	for _, p := range b.supplied.Pinned {
		if !slices.ContainsFunc(b.plans, func(pl artdirector.Plan) bool { return refslot.MatchesPlan(p, pl) }) {
			pack.References = append(pack.References, p)
		}
	}
	return pack
}
