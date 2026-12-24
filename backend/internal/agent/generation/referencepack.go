package generation

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/failburst"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/fanout"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/packbuild"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/modelroute"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// buildReferencePack has the Art Director design the Reference Pack of the Shot and makes the
// images (F-11). Character / Product / Location / Style / Lighting References come first; the
// Keyframe is made last, from those references, so that it shows the same character and product.
// The old Reference Pack is replaced only when every image was made.
// fresh is a rebuild for Repair (refslot.Set.Fresh).
func (o *Orchestrator) buildReferencePack(ctx context.Context, ref repository.ShotRef, fresh bool) (Progress, error) {
	in, set, err := o.designInput(ctx, ref)
	if err != nil {
		return Progress{}, err
	}
	plans, err := o.art.Design(ctx, in)
	if err != nil {
		return Progress{}, err
	}
	if fresh {
		set.Fresh()
	}
	plans, existing := set.Resolve(ctx, o.assets, ref.ProjectID, plans)
	b := packbuild.New(ref, plans, set, aspectRatio(in.Brief))
	for i, e := range existing {
		if e.Asset.ID != "" {
			b.Results[i] = packbuild.Made{Plan: plans[i], Asset: e.Asset, Reused: true, Pinning: e.Ref}
		}
	}

	if failed := o.generateImages(ctx, b); len(failed) > 0 {
		o.removeMade(b)
		return Progress{}, errors.Join(failburst.Distinct(failed)...)
	}

	pack := b.Pack()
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
	o.classifier.Apply(ctx, o.decisions, o.logger, decision.Scope{ProjectID: ref.ProjectID, ShotID: ref.Shot.ID}, &set)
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
func (o *Orchestrator) generateImages(ctx context.Context, b *packbuild.Build) []error {
	var first, details, keyframes, existing []int
	for i, p := range b.Plans {
		switch {
		case p.Kind == domain.RefKeyframe && !b.Results[i].Reused:
			keyframes = append(keyframes, i)
		case p.Kind == domain.RefKeyframe: // the user's own start frame stays
		case b.Results[i].Reused:
			existing = append(existing, i)
		case p.Sheet == domain.SheetDetail:
			details = append(details, i)
		default:
			first = append(first, i)
		}
	}
	shotID := b.Ref.Shot.ID
	o.notify(Progress{ShotID: shotID, Action: ActionReferencePack, Stage: StageGenerating, Message: "参照画像を生成しています", TakesTotal: len(b.Plans)})
	errs := fanout.Run(o.logger, len(first), func(k int) error { return o.generateReviewed(ctx, b, first[k], nil) })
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
		shape := slices.DeleteFunc(slices.Clone(made), func(j int) bool { return b.Plans[j].Kind != domain.RefProduct })
		if err := o.generateReviewed(ctx, b, i, o.inputsOf(b, shape)); err != nil {
			return []error{err}
		}
		made = append(made, i)
	}
	identity := slices.DeleteFunc(made, func(i int) bool {
		k := b.Plans[i].Kind
		return k != domain.RefCharacter && k != domain.RefProduct && k != domain.RefLocation
	})
	inputs := o.inputsOf(b, b.Supplied.KeyframeOrder(b.Plans, identity))
	o.notify(Progress{ShotID: shotID, Action: ActionReferencePack, Stage: StageGenerating, Message: "Keyframe を生成しています", TakesDone: len(first) + len(details), TakesTotal: len(b.Plans)})
	for _, i := range keyframes {
		if err := o.generateReviewed(ctx, b, i, inputs); err != nil {
			failed = append(failed, err)
		}
	}
	return failed
}

// inputsOf reads the images of the plans at indexes as model inputs; an unreadable one is left out.
func (o *Orchestrator) inputsOf(b *packbuild.Build, indexes []int) []modeladapter.Input {
	var out []modeladapter.Input
	for _, i := range indexes {
		if data, err := o.files.Read(b.Results[i].Asset); err == nil {
			out = append(out, modeladapter.Input{Data: data, MimeType: b.Results[i].Asset.MimeType})
		}
	}
	return out
}

// generateOne makes the image of plan i: reserves its estimate, generates it, puts it on the
// ledger and stores the file. extra are further model inputs (the images it is made from).
func (o *Orchestrator) generateOne(ctx context.Context, b *packbuild.Build, i int, extra []modeladapter.Input) error {
	p := b.Plans[i]
	projectID, shotID := b.Ref.ProjectID, b.Ref.Shot.ID
	inputs := b.Supplied.Inputs(ctx, o.newImages(projectID), p, extra)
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
	out, err := o.adapter.GenerateImageVia(ctx, pick.Route, purpose, refslot.Request(p, local.Workflow, b.Ratio, inputs))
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
	b.Results[i] = packbuild.Made{Plan: p, Output: out, Asset: asset, Use: &use}
	return nil
}

// removeMade deletes the files of the images this run generated (a reused image is not ours).
func (o *Orchestrator) removeMade(b *packbuild.Build) {
	for _, r := range b.Results {
		if r.Asset.ID != "" && !r.Reused {
			o.files.Remove(r.Asset)
		}
	}
}
