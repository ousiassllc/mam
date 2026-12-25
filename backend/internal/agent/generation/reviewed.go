package generation

import (
	"context"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/packbuild"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/refgate"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// generateReviewed is generateOne under the quality gate (refgate): a rejected image is made again with a
// correction and the supplied photo as input, and in the end the supplied photo takes its place.
func (o *Orchestrator) generateReviewed(ctx context.Context, b *packbuild.Build, i int, extra []modeladapter.Input) error {
	subject, photo, ok := refgate.SubjectOf(b.ProductPhotos(i), b.Plans[i].Kind, decision.Scope{ProjectID: b.Ref.ProjectID, ShotID: b.Ref.Shot.ID})
	if !ok {
		return o.generateOne(ctx, b, i, extra)
	}
	prompt := b.Plans[i].Prompt
	review, fallback, err := refgate.Run(ctx, o.decisions, o.logger, subject, func(ctx context.Context, correction string) (decision.Image, error) {
		inputs := extra
		if correction != "" {
			b.Plans[i].Prompt, inputs = prompt+" "+correction, append(slices.Clone(extra), photo.Input)
		}
		if err := o.generateOne(ctx, b, i, inputs); err != nil {
			return decision.Image{}, err
		}
		return decision.Image{MimeType: b.Results[i].Output.MimeType, Data: b.Results[i].Output.Data}, nil
	}, func() {
		o.files.Remove(b.Results[i].Asset)
		b.Results[i] = packbuild.Made{}
	})
	if err != nil {
		return err
	}
	if fallback {
		asset, err := o.assets.Get(ctx, b.Ref.ProjectID, photo.AssetID)
		if err != nil {
			return err
		}
		p := b.Plans[i]
		b.Results[i] = packbuild.Made{Plan: p, Asset: asset, Reused: true, Pinning: domain.Reference{Kind: p.Kind, Name: p.Name, Sheet: p.Sheet, AssetID: asset.ID, Prompt: prompt}}
	}
	b.Results[i].Review = review
	return nil
}

// rebuildReferences makes the Reference Pack of the Shot again (Repair "reference_rebuild") and reads the Shot anew. An
// end frame the user did not choose is made again from the new start frame; the Pack holds the old one until then.
func (o *Orchestrator) rebuildReferences(ctx context.Context, ref repository.ShotRef) (repository.ShotRef, error) {
	end, had := frames.Find(ref.Shot.References(), frames.End)
	if _, err := o.buildReferencePack(ctx, ref, true); err != nil {
		return ref, err
	}
	next, err := o.gens.GetShot(ctx, ref.Shot.ID)
	if err != nil || !had || end.Chosen || end.LibraryItem != "" {
		return next, err
	}
	if _, err := o.buildFrame(ctx, next, frames.End); err != nil {
		return next, err
	}
	return o.gens.GetShot(ctx, ref.Shot.ID)
}

// ReviewImages are the supplied images and the Keyframe of the Shot, for the repair router.
func (o *Orchestrator) ReviewImages(ctx context.Context, ref repository.ShotRef) []decision.Image {
	brief, err := o.projects.GetBrief(ctx, ref.ProjectID)
	if err != nil {
		o.logger.Warn("read brief for the repair router failed", "project_id", ref.ProjectID, "err", err)
		return nil
	}
	return refgate.Look(ctx, o.newImages(ref.ProjectID), brief.Assets, ref.Shot.References())
}
