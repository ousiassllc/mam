package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/editmeasure"
	"github.com/ousiassllc/mam/backend/internal/service/editplace"
)

// Timeline returns the latest Edit Timeline of the Project for the editor (ErrNotFound before the
// first Rough Cut).
func (s *EditorService) Timeline(ctx context.Context, projectID, branchID string) (TimelineView, error) {
	if _, err := s.getProject(ctx, projectID); err != nil {
		return TimelineView{}, err
	}
	ver, err := s.editors.LatestEditTimeline(ctx, projectID, branchID)
	if err != nil {
		return TimelineView{}, notFound(err)
	}
	return s.timelineView(ctx, ver)
}

func (s *EditorService) timelineView(ctx context.Context, ver domain.EditTimelineVersion) (TimelineView, error) {
	idx, err := s.shotIndex(ctx, ver.ProjectID, ver.BranchID)
	if err != nil {
		return TimelineView{}, err
	}
	project, err := s.getProject(ctx, ver.ProjectID)
	if err != nil {
		return TimelineView{}, err
	}
	v := TimelineView{EditTimelineVersion: ver, Editable: project.State.CanEdit(), Clips: make([]ClipView, len(ver.Timeline.Clips)), Duration: ver.Timeline.Duration()}
	starts := ver.Timeline.Starts()
	for i, c := range ver.Timeline.Clips {
		cv := ClipView{EditClip: c, Start: starts[i], Label: idx.labels[c.ShotID], VideoURL: domain.TakeVideoURL(c.TakeID), ThumbnailURL: domain.TakeThumbnailURL(c.TakeID)}
		if cv.Label == "" {
			cv.Label = fmt.Sprintf("クリップ %d", i+1)
		}
		if r, ok := idx.byID[c.ShotID]; ok {
			cv.Objective = r.Shot.Objective
		}
		v.Clips[i] = cv
	}
	if j, err := s.editors.LatestEditorJudge(ctx, ver.ID); err == nil {
		v.Judge = &j
	} else if !errors.Is(err, repository.ErrNotFound) {
		return TimelineView{}, err
	}
	return v, nil
}

// RoughCut makes the Rough Cut from the Selected Takes of every Shot of the trunk of the Project,
// or of its Branch (POST /projects/:id/edit/rough-cut), and starts EDITING. Every Shot needs a
// Selected Take with a file. The Editor Agent then edits what the Production Template ranks (Pace,
// Hook, CTA Timing, Caption: editor.Advance) and additional Shots the Reshoot Loop already put in
// stay in the cut, after the Shot they follow.
func (s *EditorService) RoughCut(ctx context.Context, projectID, branchID string) (EditorView, error) {
	release, err := s.acquire(projectID)
	if err != nil {
		return EditorView{}, err
	}
	defer release()

	project, err := s.getProject(ctx, projectID)
	if err != nil {
		return EditorView{}, err
	}
	idx, err := s.shotIndex(ctx, projectID, branchID)
	if err != nil {
		return EditorView{}, err
	}
	reshoots, err := s.editors.ListReshoots(ctx, projectID)
	if err != nil {
		return EditorView{}, err
	}
	sources, err := s.loadSources(ctx, selectedTakeIDs(idx.order))
	if err != nil {
		return EditorView{}, err
	}
	cuts, missing := editplace.StoryCuts(ctx, idx.order, idx.labels, idx.scene, reshoots, sources.selectedCut)
	switch {
	case len(missing) > 0:
		return EditorView{}, invalid("", "Selected Take（ファイルのある採用 Take）がない Shot があります: %s", strings.Join(missing, "、"))
	case len(cuts) == 0:
		return EditorView{}, invalid("", "Shot がまだありません。Scene / Shot を作成してから Rough Cut を作ってください")
	}
	cuts = editplace.PlaceReshoots(ctx, cuts, idx.byID, reshoots, sources.selectedCut)
	tl, notes, err := s.editRoughCut(ctx, project, idx, branchID, cuts)
	if err != nil {
		return EditorView{}, err
	}
	// The state change and the stored version go together, even when the caller stops meanwhile.
	persist := context.WithoutCancel(ctx)
	if err := s.toEditing(persist, project); err != nil {
		return EditorView{}, err
	}
	if _, err := s.editors.SaveEditTimeline(persist, projectID, branchID, "", tl); err != nil {
		return EditorView{}, notFound(err)
	}
	text := fmt.Sprintf("Rough Cut を作成しました（%d クリップ / %.1f 秒）。タイムラインで並べ替え・Cut Point・Transition・字幕を編集できます。", len(tl.Clips), tl.Duration())
	if len(notes) > 0 {
		text += fmt.Sprintf("\nProduction Template（%s）に合わせて編集しました:\n・%s", project.ProductionTemplate.Label(), strings.Join(notes, "\n・"))
	}
	s.announce(ctx, projectID, assistantText(text))
	return s.View(ctx, projectID, branchID)
}

// editRoughCut turns the cuts into the Edit Timeline: it keeps the clips of the Shots the user cut
// by hand and lets the Editor Agent edit what the Production Template ranks. The notes say what it did.
func (s *EditorService) editRoughCut(ctx context.Context, project domain.Project, idx shotIndex, branchID string, cuts []editor.ShotCut) (domain.EditTimeline, []string, error) {
	tl, err := editor.RoughCut(cuts).Normalize()
	if err != nil {
		return domain.EditTimeline{}, nil, invalid("", "%s", editplace.Message(err))
	}
	tl, kept, err := s.keepFixedClips(ctx, idx, project.ID, branchID, tl)
	if err != nil {
		return domain.EditTimeline{}, nil, err
	}
	brief, _, err := s.briefOptions(ctx, project.ID)
	if err != nil {
		return domain.EditTimeline{}, nil, err
	}
	facts, err := s.shotFacts(ctx, idx, tl)
	if err != nil {
		return domain.EditTimeline{}, nil, err
	}
	style, err := s.styles.Recut(ctx, project.ID, branchID)
	if err != nil {
		return domain.EditTimeline{}, nil, err
	}
	tl, notes := editplace.Finish(editor.JudgeInput{Brief: brief, Template: project.ProductionTemplate, Timeline: tl, Shots: facts}, kept, style)
	if tl, err = tl.Normalize(); err != nil {
		return domain.EditTimeline{}, nil, invalid("", "%s", editplace.Message(err))
	}
	// The clips are measured now: the Editor Judge then has them at once, and an error of its model is that of the call.
	editmeasure.Direction(ctx, s.styles, project.ID, s.tools, s.takes, s.assetPath, tl)
	return tl, notes, nil
}

// keepFixedClips puts back, into a Rough Cut that is made again, the clips of the Shots whose
// Editing is MANUAL or LOCK (spec/spec.md §6): the AI does not re-cut what the user cut. A clip
// whose Take file is gone is not brought back, since it could not be played, unless the Shot has
// another Selected Take now: the cut is then moved to that Take. It also returns the Shots whose
// clip it brought back.
func (s *EditorService) keepFixedClips(ctx context.Context, idx shotIndex, projectID, branchID string, fresh domain.EditTimeline) (domain.EditTimeline, map[string]bool, error) {
	fixed, err := s.editingFixed(ctx, idx, fresh)
	if err != nil || len(fixed) == 0 {
		return fresh, nil, err
	}
	prev, err := s.editors.LatestEditTimeline(ctx, projectID, branchID)
	if errors.Is(err, repository.ErrNotFound) {
		return fresh, nil, nil
	}
	if err != nil {
		return domain.EditTimeline{}, nil, err
	}
	sources, err := s.loadSources(ctx, prev.Timeline.TakeIDs())
	if err != nil {
		return domain.EditTimeline{}, nil, err
	}
	kept, usable, err := editplace.KeepFixed(fresh, prev.Timeline, fixed, func(takeID string) bool {
		_, ok := sources.take(ctx, takeID)
		return ok
	})
	if err != nil {
		return domain.EditTimeline{}, nil, invalid("", "%s", editplace.Message(err))
	}
	return kept, usable, nil
}

// SaveTimeline saves an edited timeline as the next version (PUT /edit-timelines/:id). id is the
// version the editor was showing: when a newer one exists the save is refused (ErrConflict), so
// that an old editor cannot overwrite a newer edit. Saving takes the Project back to EDITING. What
// req changes from that version is flagged as set by hand (editplace.MarkManual).
func (s *EditorService) SaveTimeline(ctx context.Context, id string, req editplace.SaveRequest) (TimelineView, error) {
	base, err := s.editors.GetEditTimeline(ctx, id)
	if err != nil {
		return TimelineView{}, notFound(err)
	}
	release, err := s.acquire(base.ProjectID)
	if err != nil {
		return TimelineView{}, err
	}
	defer release()

	project, err := s.getProject(ctx, base.ProjectID)
	if err != nil {
		return TimelineView{}, err
	}
	idx, err := s.shotIndex(ctx, project.ID, base.BranchID)
	if err != nil {
		return TimelineView{}, err
	}
	sources, err := s.loadSources(ctx, req.TakeIDs())
	if err != nil {
		return TimelineView{}, err
	}
	tl := req.Timeline(base.Timeline)
	refused := editplace.CheckClips(tl.Clips, idx.byID, idx.labels, func(takeID string) (string, float64, bool) {
		src, ok := sources.take(ctx, takeID)
		return sources.shotOf(takeID), src.seconds, ok
	})
	if refused != "" {
		return TimelineView{}, invalid("clips", "%s", refused)
	}
	norm, err := tl.Normalize()
	if err != nil {
		return TimelineView{}, invalid("clips", "%s", editplace.Message(err))
	}
	editplace.MarkManual(&norm, base.Timeline)
	if latest, err := s.editors.LatestEditTimeline(ctx, project.ID, base.BranchID); err != nil {
		return TimelineView{}, notFound(err)
	} else if latest.ID != id {
		return TimelineView{}, conflict("別の編集が保存されています。画面を更新してから編集し直してください")
	}
	if err := s.toEditing(ctx, project); err != nil {
		return TimelineView{}, err
	}
	ver, err := s.editors.SaveEditTimeline(ctx, project.ID, base.BranchID, id, norm)
	switch {
	case errors.Is(err, repository.ErrStale):
		return TimelineView{}, conflict("別の編集が保存されています。画面を更新してから編集し直してください")
	case err != nil:
		return TimelineView{}, notFound(err)
	}
	s.recordIntervention(ctx, domain.Intervention{ProjectID: project.ID, Kind: domain.InterventionEditTimeline, Override: true})
	return s.timelineView(ctx, ver)
}
