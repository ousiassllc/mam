package service

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// editingFixed lists the Shots of the timeline whose Editing parameter is MANUAL or LOCK.
func (s *EditorService) editingFixed(ctx context.Context, idx shotIndex, tl domain.EditTimeline) (map[string]bool, error) {
	fixed := map[string]bool{}
	for _, c := range tl.Clips {
		if _, ok := idx.byID[c.ShotID]; !ok || fixed[c.ShotID] {
			continue
		}
		locks, err := s.locks.ShotLocks(ctx, c.ShotID)
		if err != nil {
			return nil, err
		}
		if locks.Mode(domain.ParamEditing) != domain.LockAuto {
			fixed[c.ShotID] = true
		}
	}
	return fixed, nil
}

// shotFacts is what the Editor Judge needs to know about the Shots of the clips.
func (s *EditorService) shotFacts(ctx context.Context, idx shotIndex, tl domain.EditTimeline) (map[string]editor.ShotFacts, error) {
	facts := make(map[string]editor.ShotFacts, len(tl.Clips))
	fixed, err := s.editingFixed(ctx, idx, tl)
	if err != nil {
		return nil, err
	}
	sources, err := s.loadSources(ctx, tl.TakeIDs()) // a failed read is not a missing file: the Editor Judge must not report one
	if err != nil {
		return nil, err
	}
	for _, c := range tl.Clips {
		r, ok := idx.byID[c.ShotID]
		if !ok {
			continue
		}
		f := editor.ShotFacts{Label: idx.labels[c.ShotID], Objective: r.Shot.Objective, SelectedTakeID: r.Shot.SelectedTakeID, EditingFixed: fixed[c.ShotID]}
		if sb, ok := r.Shot.Storyboard(); ok {
			f.Dialogue, f.Telop, f.Texts = sb.Dialogue, sb.Telop, sb.Texts
		}
		if spec, ok := r.Shot.CanonicalSpec(); ok {
			f.HasProduct, f.CameraMoves = spec.Product != nil, spec.Camera.Moves()
		}
		_, f.TakeReady = sources.take(ctx, c.TakeID)
		facts[c.ShotID] = f
	}
	return facts, nil
}
