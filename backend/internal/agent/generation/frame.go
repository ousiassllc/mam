package generation

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/artdirector"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/framegen"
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
	b := &packBuild{ref: ref, plans: []artdirector.Plan{plan}, ratio: aspectRatio(brief), results: make([]madeReference, 1)}
	o.notify(Progress{ShotID: ref.Shot.ID, Action: ActionReferencePack, Stage: StageGenerating, Message: f.Label() + "を生成しています", TakesTotal: 1})
	if err := o.generateOne(ctx, b, 0, inputs); err != nil {
		return Progress{}, err
	}
	made := b.results[0]
	pack := repository.NewReferencePack{
		ProjectID: ref.ProjectID, ShotID: ref.Shot.ID, Assets: []domain.Asset{made.asset},
		References: frames.Put(ref.Shot.References(), f, domain.Reference{AssetID: made.asset.ID, Prompt: plan.Prompt, Model: made.output.Model, Use: made.use}),
	}
	if err := o.gens.SaveReferencePack(context.WithoutCancel(ctx), pack); err != nil {
		o.removeMade(b)
		return Progress{}, err
	}
	o.announceKeyframes(ctx, b)
	return Progress{TakesDone: 1, TakesTotal: 1}, nil
}
