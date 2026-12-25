package generation

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/framegen"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/packbuild"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refslot"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// StartFrame begins (re)making the start or end frame of the Shot alone (Issue #1303). It fails like StartReferencePack, and with framegen.ErrNoStartFrame when the Shot has no
// Keyframe.
func (o *Orchestrator) StartFrame(ctx context.Context, shotID string, f frames.Frame) (domain.Job, error) {
	ref, err := o.gens.GetShot(ctx, shotID)
	if err != nil {
		return domain.Job{}, err
	}
	if _, ok := frames.Find(ref.Shot.References(), frames.Start); !ok {
		return domain.Job{}, framegen.ErrNoStartFrame()
	}
	return o.startImages(ctx, ref, payload{Action: ActionReferencePack, ShotID: shotID, Frame: f})
}

// buildFrame makes one frame of the Shot and puts it in the Reference Pack, the rest of which stays. The image is made by generateOne, like every image of a Pack.
func (o *Orchestrator) buildFrame(ctx context.Context, ref repository.ShotRef, f frames.Frame) (Progress, error) {
	brief, err := o.projects.GetBrief(ctx, ref.ProjectID)
	if err != nil {
		return Progress{}, err
	}
	plan, inputs, err := framegen.Prepare(ctx, o.newImages(ref.ProjectID), ref.Shot, f, len(brief.Assets) > 0)
	if err != nil {
		return Progress{}, err
	}
	set, err := refslot.Load(ctx, o.supplied, o.newImages(ref.ProjectID), ref.ProjectID, brief.Assets, ref.Shot, domain.WorldContext{})
	if err != nil {
		return Progress{}, err
	}
	o.classifier.Apply(ctx, o.decisions, o.logger, decision.Scope{ProjectID: ref.ProjectID, ShotID: ref.Shot.ID}, &set)
	b := packbuild.New(ref, []artdirector.Plan{plan}, set, aspectRatio(brief))
	b.Kept = ref.Shot.References()
	o.notify(Progress{ShotID: ref.Shot.ID, Action: ActionReferencePack, Stage: StageGenerating, Message: f.Label() + "を生成しています", TakesTotal: 1})
	if err := o.generateReviewed(ctx, b, 0, inputs); err != nil {
		return Progress{}, err
	}
	made := b.Results[0]
	pack := repository.NewReferencePack{
		ProjectID: ref.ProjectID, ShotID: ref.Shot.ID,
		References: frames.Put(ref.Shot.References(), f, domain.Reference{AssetID: made.Asset.ID, Prompt: plan.Prompt, Model: made.Output.Model, Use: made.Use, Review: made.Review}),
	}
	if !made.Reused { // a supplied photo the gate fell back to is an asset already
		pack.Assets = []domain.Asset{made.Asset}
	}
	if err := o.gens.SaveReferencePack(context.WithoutCancel(ctx), pack); err != nil {
		o.removeMade(b)
		return Progress{}, err
	}
	o.announceKeyframes(ctx, b)
	return Progress{TakesDone: 1, TakesTotal: 1}, nil
}
