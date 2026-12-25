package promotion

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/repository/draftrepo"
)

// draftTake is a draft Take with what a promotion of it needs.
type draftTake struct {
	info   domain.TakeInfo
	record draftrepo.Record
}

// Shot returns the Takes of the Shot, oldest first.
func (s *Service) Shot(ctx context.Context, shotID string) (draft.ShotTakes, error) {
	ref, err := s.Shots.GetShot(ctx, shotID)
	if err != nil {
		return draft.ShotTakes{}, missing(err, "Shot")
	}
	policy, err := s.Policies.Get(ctx, ref.ProjectID)
	if err != nil {
		return draft.ShotTakes{}, missing(err, "プロジェクト")
	}
	takes, records, err := s.takes(ctx, shotID)
	if err != nil {
		return draft.ShotTakes{}, err
	}
	out := draft.ShotTakes{ShotID: shotID, ProjectID: ref.ProjectID, Enabled: policy.Draft, Takes: make([]draft.TakeOption, len(takes))}
	labels := map[string]string{}
	for i, t := range takes {
		labels[t.ID] = domain.TakeLabel(i)
	}
	best := recommended(takes, records)
	for i, t := range takes {
		rec := records[t.ID]
		v := draft.TakeOption{
			ID: t.ID, Label: labels[t.ID], Stage: string(rec.Stage), StageLabel: rec.Stage.Label(), Method: rec.Method.Label(),
			PromotedFrom: labels[rec.PromotedFrom], PromotedFromID: rec.PromotedFrom, Resolution: t.Resolution, ModelName: t.ModelName,
			Selected: t.Adopted, Recommended: t.ID == best,
		}
		if rec.Stage == draft.StageDraft && t.Usable() {
			out.HasDrafts = true
			if s.Adapter != nil && s.Starter != nil {
				if err := s.choices(ctx, policy.Quality, draftTake{t, rec}, &v); err != nil {
					return draft.ShotTakes{}, err
				}
			}
		}
		out.Takes[i] = v
	}
	return out, nil
}

func (s *Service) takes(ctx context.Context, shotID string) ([]domain.TakeInfo, map[string]draftrepo.Record, error) {
	takes, err := s.Takes.ShotTakes(ctx, shotID)
	if err != nil {
		return nil, nil, err
	}
	records, err := s.repo.ShotRecords(ctx, shotID)
	return takes, records, err
}

// recommended is the draft Take to promote when the user names none: the Selected Take when it is a usable draft, else the AI Video Judge's
// best among the usable drafts ("" when there is neither).
func recommended(takes []domain.TakeInfo, records map[string]draftrepo.Record) string {
	var drafts []domain.TakeInfo
	for _, t := range takes {
		if records[t.ID].Stage != draft.StageDraft || !t.Usable() {
			continue
		}
		if t.Adopted {
			return t.ID
		}
		drafts = append(drafts, t)
	}
	id, _, _ := domain.PickTake(drafts)
	return id
}
