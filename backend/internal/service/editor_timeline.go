package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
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
	if tl, err = s.keepFixedClips(ctx, idx, project.ID, branchID, tl); err != nil {
		return domain.EditTimeline{}, nil, err
	}
	in, err := s.judgeInput(ctx, project, branchID, tl)
	if err != nil {
		return domain.EditTimeline{}, nil, err
	}
	tl, notes := editor.Advance(in)
	if tl, err = tl.Normalize(); err != nil {
		return domain.EditTimeline{}, nil, invalid("", "%s", editplace.Message(err))
	}
	return tl, notes, nil
}

// keepFixedClips puts back, into a Rough Cut that is made again, the clips of the Shots whose
// Editing is MANUAL or LOCK (spec/spec.md §6): the AI does not re-cut what the user cut. A clip
// whose Take file is gone is not brought back, since it could not be played, unless the Shot has
// another Selected Take now: the cut is then moved to that Take.
func (s *EditorService) keepFixedClips(ctx context.Context, idx shotIndex, projectID, branchID string, fresh domain.EditTimeline) (domain.EditTimeline, error) {
	fixed, err := s.editingFixed(ctx, idx, fresh)
	if err != nil || len(fixed) == 0 {
		return fresh, err
	}
	prev, err := s.editors.LatestEditTimeline(ctx, projectID, branchID)
	if errors.Is(err, repository.ErrNotFound) {
		return fresh, nil
	}
	if err != nil {
		return domain.EditTimeline{}, err
	}
	sources, err := s.loadSources(ctx, clipTakeIDs(prev.Timeline.Clips))
	if err != nil {
		return domain.EditTimeline{}, err
	}
	freshTake := make(map[string]string, len(fresh.Clips))
	for _, c := range fresh.Clips {
		freshTake[c.ShotID] = c.TakeID
	}
	usable := make(map[string]bool, len(fixed))
	for _, c := range prev.Timeline.Clips {
		if !fixed[c.ShotID] {
			continue
		}
		if _, ok := sources.take(ctx, c.TakeID); ok || freshTake[c.ShotID] != c.TakeID {
			usable[c.ShotID] = true
		}
	}
	kept, err := editor.KeepFixedClips(fresh, prev.Timeline, usable).Normalize()
	if err != nil {
		return domain.EditTimeline{}, invalid("", "%s", editplace.Message(err))
	}
	return kept, nil
}

// SaveTimeline saves an edited timeline as the next version (PUT /edit-timelines/:id). id is the
// version the editor was showing: when a newer one exists the save is refused (ErrConflict), so
// that an old editor cannot overwrite a newer edit. Saving takes the Project back to EDITING.
func (s *EditorService) SaveTimeline(ctx context.Context, id string, tl domain.EditTimeline) (TimelineView, error) {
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
	sources, err := s.loadSources(ctx, clipTakeIDs(tl.Clips))
	if err != nil {
		return TimelineView{}, err
	}
	for i := range tl.Clips {
		c := &tl.Clips[i]
		r, ok := idx.byID[c.ShotID]
		if !ok {
			return TimelineView{}, invalid("clips", "クリップ %d の Shot がこの Project にありません", i+1)
		}
		src, ok := sources.take(ctx, c.TakeID)
		if !ok {
			return TimelineView{}, invalid("clips", "クリップ %d（%s）の Take のファイルが見つかりません", i+1, idx.labels[r.Shot.ID])
		}
		if sources.shotOf(c.TakeID) != r.Shot.ID {
			return TimelineView{}, invalid("clips", "クリップ %d の Take は %s の Take ではありません", i+1, idx.labels[r.Shot.ID])
		}
		c.SourceSeconds = src.seconds // the file decides; the client's value is not trusted
	}
	norm, err := tl.Normalize()
	if err != nil {
		return TimelineView{}, invalid("clips", "%s", editplace.Message(err))
	}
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
