package service

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
)

// resumeReshoots is the return of the Editor → Reshoot Loop: it puts the additional Shots that
// have their Selected Take into the Edit Timeline of the trunk / Branch that asked for them and
// takes the Project back to EDITING. It runs on the ResumeEditing worker, and does nothing for a
// round whose Shots are not all ready.
func (s *EditorService) resumeReshoots(ctx context.Context) {
	ids, err := s.editors.ProjectsWithPendingReshoots(ctx)
	if err != nil {
		s.logger.Error("list projects with pending additional shots failed", "err", err)
		return
	}
	for _, id := range ids {
		if err := s.applyReshoots(ctx, id); err != nil {
			s.logger.Error("put additional shots into the edit timeline failed", "project_id", id, "err", err)
		}
	}
}

// reshootRound is the additional Shots one Reshoot round of a trunk / Branch asked for.
type reshootRound struct {
	branch string
	reqs   []domain.ReshootRequest
}

// pendingRounds groups the pending requests of the Project by round, in the order they were asked.
func (s *EditorService) pendingRounds(ctx context.Context, projectID string) ([]reshootRound, error) {
	pending, err := s.editors.PendingReshoots(ctx, projectID)
	if err != nil {
		return nil, err
	}
	type key struct {
		branch string
		number int
	}
	index := map[key]int{}
	var rounds []reshootRound
	for _, r := range pending {
		k := key{r.BranchID, r.Round}
		i, seen := index[k]
		if !seen {
			i = len(rounds)
			index[k] = i
			rounds = append(rounds, reshootRound{branch: r.BranchID})
		}
		rounds[i].reqs = append(rounds[i].reqs, r)
	}
	return rounds, nil
}

// anyRoundReady tells whether a round has all its Shots selected. It does not hold the editing
// stage: a round that still waits must not make a stage of the user (Final QC, a preview) busy.
func (s *EditorService) anyRoundReady(ctx context.Context, projectID string) (bool, error) {
	rounds, err := s.pendingRounds(ctx, projectID)
	if err != nil {
		return false, err
	}
	for _, k := range rounds {
		sources, err := s.roundSources(ctx, projectID, k.branch, k.reqs)
		if err != nil {
			return false, err
		}
		if sources != nil {
			return true, nil
		}
	}
	return false, nil
}

func (s *EditorService) applyReshoots(ctx context.Context, projectID string) error {
	if ready, err := s.anyRoundReady(ctx, projectID); err != nil || !ready {
		return err // every round still waits: the selection of its last Take wakes the worker again
	}
	release, err := s.acquire(projectID)
	if err != nil {
		// Another stage runs. Nothing else would bring us back (the last job may already be done), so
		// the stage wakes the worker when it is released. The second try closes the gap in which it
		// was released before the mark was set.
		s.missed.Store(projectID, struct{}{})
		if release, err = s.acquire(projectID); err != nil {
			return nil
		}
		s.missed.Delete(projectID)
	}
	trunk, err := s.applyPendingRounds(ctx, projectID, release)
	if err != nil || trunk == nil {
		return err
	}
	return s.autoJudgeReshot(ctx, projectID, *trunk)
}

// applyPendingRounds applies every ready round with the stage held and releases it. It returns
// the version the trunk's round made, nil when there is none.
func (s *EditorService) applyPendingRounds(ctx context.Context, projectID string, release func()) (*domain.EditTimelineVersion, error) {
	defer release()
	rounds, err := s.pendingRounds(ctx, projectID)
	if err != nil {
		return nil, err
	}
	var trunk *domain.EditTimelineVersion
	for _, k := range rounds {
		ver, err := s.applyRound(ctx, projectID, k.branch, k.reqs)
		if err != nil {
			return nil, err
		}
		if ver != nil && k.branch == "" {
			trunk = ver
		}
	}
	return trunk, nil
}

// autoJudgeReshot has the Editor Judge look at the trunk version that holds the additional Shots
// when the Project is AUTO, as it did for the Rough Cut: PASS goes on to AUDIO, NEED_SHOT asks the
// next round within the Retry Policy (and escalates at its limit), Re-edit stops for the user. A
// DIRECTOR Project waits for the user to run the Judge.
func (s *EditorService) autoJudgeReshot(ctx context.Context, projectID string, ver domain.EditTimelineVersion) error {
	project, err := s.getProject(ctx, projectID)
	if err != nil || project.Mode != domain.ModeAuto || project.State != domain.StateEditing {
		return err
	}
	if _, err := s.JudgeTimeline(ctx, ver.ID); err != nil {
		if errors.Is(err, ErrStageBusy) || errors.Is(err, ErrNotFound) || ctx.Err() != nil {
			return nil
		}
		s.announce(ctx, projectID, assistantText(fmt.Sprintf("追加 Shot を入れた編集の Editor Judge を自動で実行できませんでした: %s\n編集画面から Editor Judge を実行してください。", err)))
		return err
	}
	return nil
}

// applyRound puts the Shots of one round into the latest Edit Timeline of the series, each after
// the Shot it follows, as one new version, and takes the Project back to EDITING. A round whose
// Shots are not all ready waits, and so does a round of a Project that cannot be edited (READY,
// EXPORTED, AWAITING_APPROVAL); the version is nil when nothing was applied.
func (s *EditorService) applyRound(ctx context.Context, projectID, branchID string, reqs []domain.ReshootRequest) (*domain.EditTimelineVersion, error) {
	sources, err := s.roundSources(ctx, projectID, branchID, reqs)
	if err != nil || sources == nil {
		return nil, err
	}
	latest, err := s.editors.LatestEditTimeline(ctx, projectID, branchID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	brief, _, err := s.briefOptions(ctx, projectID)
	if err != nil {
		return nil, err
	}
	clips := insertRound(latest.Timeline.Clips, reqs, sources)
	editor.MarkInserted(clips, reqs, brief.RequiredTexts)
	project, err := s.getProject(ctx, projectID)
	if err != nil {
		return nil, err
	}
	editor.DefaultMotion(clips, project.ProductionTemplate, func(c domain.EditClip) bool {
		return slices.ContainsFunc(reqs, func(r domain.ReshootRequest) bool { return r.ShotID == c.ShotID })
	})
	tl, err := domain.EditTimeline{Clips: clips}.Normalize()
	if err != nil {
		return nil, fmt.Errorf("additional shots do not fit the timeline: %w", err)
	}
	ids := make([]string, len(reqs))
	for i, r := range reqs {
		ids[i] = r.ID
	}
	// The state goes first, as in Rough Cut and SaveTimeline: a Project that cannot be edited (READY /
	// EXPORTED were judged, mixed and checked for the version they have; AWAITING_APPROVAL waits for the
	// user) keeps its Edit Timeline, and the round waits for the Project to be edited again.
	if err := s.toEditing(ctx, project); err != nil {
		if errors.Is(err, ErrConflict) {
			return nil, nil
		}
		return nil, err
	}
	ver, err := s.editors.SaveReshootApplied(ctx, projectID, branchID, latest.ID, tl, ids)
	if err != nil {
		if errors.Is(err, repository.ErrStale) || errors.Is(err, repository.ErrConflict) {
			return nil, nil // edited or applied meanwhile: the next trigger looks again
		}
		return nil, err
	}
	msg := fmt.Sprintf("追加 Shot %d 件を編集タイムラインに入れました。編集に戻ります。", len(reqs))
	if project.Mode == domain.ModeAuto && branchID == "" {
		msg += "Editor Judge をもう一度実行します。"
	} else {
		msg += "タイムラインを確認して、もう一度 Editor Judge を実行してください。"
	}
	s.announce(ctx, projectID, assistantText(msg))
	return &ver, nil
}

// roundSources reads the Selected Take of every Shot of the round. It is nil (and the error nil)
// while a Shot of the round is still being made.
func (s *EditorService) roundSources(ctx context.Context, projectID, branchID string, reqs []domain.ReshootRequest) ([]cutSource, error) {
	idx, err := s.shotIndex(ctx, projectID, branchID)
	if err != nil {
		return nil, err
	}
	shots := make([]repository.ShotRef, 0, len(reqs))
	for _, r := range reqs {
		ref, known := idx.byID[r.ShotID]
		if !known {
			return nil, nil
		}
		shots = append(shots, ref)
	}
	found, err := s.loadSources(ctx, selectedTakeIDs(shots))
	if err != nil {
		return nil, err
	}
	sources := make([]cutSource, len(reqs))
	for i, ref := range shots {
		src, ok := found.selected(ctx, ref.Shot)
		if !ok {
			return nil, nil // still being made
		}
		sources[i] = src
	}
	return sources, nil
}

// insertRound puts the clips of the round into a copy of clips, each after the Shot it follows. A
// Shot a Rough Cut made since already has is skipped.
func insertRound(clips []domain.EditClip, reqs []domain.ReshootRequest, sources []cutSource) []domain.EditClip {
	clips = slices.Clone(clips)
	placed := map[string]bool{}
	for i, r := range reqs {
		if slices.ContainsFunc(clips, func(c domain.EditClip) bool { return c.ShotID == r.ShotID }) {
			continue
		}
		out := r.DurationSeconds
		if sources[i].seconds > 0 {
			out = min(out, sources[i].seconds)
		}
		clip := domain.EditClip{
			ShotID: r.ShotID, TakeID: sources[i].takeID, Kind: r.Kind, SourceSeconds: sources[i].seconds, Out: out,
			Transition: domain.Transition{Type: editfx.TransitionCut},
		}
		at := editplace.Insertion(len(clips), func(j int) string { return clips[j].ShotID }, r.AfterShotID, placed)
		clips = slices.Insert(clips, at, clip)
		placed[r.ShotID] = true
	}
	return clips
}
