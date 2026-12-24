package generation

import (
	"context"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/agent/generation/promote"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Promote queues the finishing of a draft Take of the Shot (Issue #1305) as a job of the Shot, so that it claims the Shot, reports progress
// and fails like a generation. j is checked by the caller.
func (o *Orchestrator) Promote(ctx context.Context, shotID string, j promote.Job) (domain.Job, error) {
	ref, err := o.gens.GetShot(ctx, shotID)
	if err != nil {
		return domain.Job{}, err
	}
	return o.enqueue(ctx, ref, payload{Action: ActionPromote, ShotID: shotID, Promote: &j})
}

// promote runs a promotion: the draft Take is made again at the full resolution, or upscaled. The new Take becomes the Selected Take of the
// Shot, in place of the draft it was made from.
func (o *Orchestrator) promote(ctx context.Context, ref repository.ShotRef, j promote.Job) (Progress, error) {
	o.notify(Progress{ShotID: ref.Shot.ID, Action: ActionPromote, Stage: StageGenerating, Message: "選んだ Take を仕上げています", TakesTotal: 1})
	var (
		takeID string
		err    error
	)
	if j.Method == draft.MethodUpscale {
		takeID, err = promote.Runner{Adapter: o.adapter, Files: o.files, Gens: o.gens}.Upscale(ctx, ref.ProjectID, ref.Shot.ID, j)
		if err == nil {
			o.announcePromoted(ctx, ref, takeID, j)
		}
	} else {
		takeID, err = o.rerender(ctx, ref, j)
	}
	if err != nil {
		return Progress{}, err
	}
	if o.selectTake != nil {
		if err := o.selectTake(context.WithoutCancel(ctx), takeID); err != nil {
			o.logger.Warn("select promoted take failed", "take_id", takeID, "err", err)
		}
	}
	o.judgeTake(ctx, takeID)
	return Progress{TakesDone: 1, TakesTotal: 1}, nil
}

// rerender makes the draft Take again with the same model, Shot Spec and References at the full resolution. The video APIs take no seed from
// mam, so the picture can differ from the draft.
func (o *Orchestrator) rerender(ctx context.Context, ref repository.ShotRef, j promote.Job) (string, error) {
	shot := ref.Shot
	shot.ShotSpec = j.Spec
	spec, ok := shot.CanonicalSpec()
	if !ok {
		return "", ErrNoSpec
	}
	policy, err := o.policies.Get(ctx, ref.ProjectID)
	if err != nil {
		return "", err
	}
	brand, err := o.brandConstraints(ctx, ref.ProjectID)
	if err != nil {
		return "", err
	}
	brief, err := o.projects.GetBrief(ctx, ref.ProjectID)
	if err != nil {
		return "", err
	}
	if err := errors.Join(brand.CheckText(spec.BrandText()), o.adapter.Gate.Check(j.Target.Model)); err != nil {
		return "", err
	}
	job, err := videoJob(ctx, o.newImages(ref.ProjectID), spec, brief, shot, j.Lineage.References)
	if err != nil {
		return "", err
	}
	ref.Shot = shot // the sound recorded with the Take is that of the snapshot
	s := Strategy{
		Policy: policy.Quality, Primary: j.Target, Fallback: j.Target, Takes: 1, DurationSeconds: j.Seconds,
		CostPerTake: o.adapter.Config().VideoCost(j.Target, j.Seconds), Mark: j.Mark(),
	}
	return o.makeTake(ctx, ref, domain.PromptVersion{ID: j.PromptVersionID}, s, job, j.Lineage, fmt.Sprintf("%s · %sで仕上げた Take", ref.Label(), j.Method.Label()), policy.Effective().MaxGenerationTime, "")
}

// announcePromoted posts the card of an upscaled Take (a regenerated one has the card makeTake posts).
func (o *Orchestrator) announcePromoted(ctx context.Context, ref repository.ShotRef, takeID string, j promote.Job) {
	card := domain.ChatMessage{
		Role: domain.RoleAssistant, Kind: domain.KindTake, RefID: takeID,
		Content: domain.EncodeTakeCardBody(domain.TakeCardBody{
			Title:   j.Mark().Title(fmt.Sprintf("%s · %sで仕上げた Take", ref.Label(), j.Method.Label())),
			Summary: fmt.Sprintf("%s（%s・%.0f 秒）", j.Model, j.Target.Resolution, j.Seconds),
			ShotID:  ref.Shot.ID, VideoURL: domain.TakeVideoURL(takeID), PosterURL: domain.TakeThumbnailURL(takeID),
		}),
	}
	if err := o.chat.Announce(context.WithoutCancel(ctx), ref.ProjectID, card); err != nil {
		o.logger.Error("post promoted take card failed", "take_id", takeID, "err", err)
	}
}
