package service

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/autoedit"
	"github.com/ousiassllc/mam/backend/internal/service/editmeasure"
)

// judgeAuto has the Rough Cut of an AUTO Project judged, and re-edited while the verdict is Re-edit (autoedit.Run).
func (s *EditorService) judgeAuto(ctx context.Context, projectID, id string) error {
	return autoedit.Run(ctx, id, autoedit.Steps{
		Agent: s.judge, Store: s.editors,
		Say: func(text string) { s.announce(ctx, projectID, assistantText(text)) },
		Judge: func(ctx context.Context, id string) (domain.EditTimelineVersion, []domain.EditorFinding, error) {
			v, err := s.JudgeTimeline(ctx, id)
			if err != nil || v.Project.State != domain.StateEditing || v.Timeline == nil || v.Timeline.Judge == nil || v.Timeline.Judge.Verdict != domain.EditorReEdit {
				return domain.EditTimelineVersion{}, nil, err
			}
			return v.Timeline.EditTimelineVersion, v.Timeline.Judge.Findings, nil
		},
		Claim: func(ctx context.Context, ver domain.EditTimelineVersion) (editor.JudgeInput, func(), error) {
			release, err := s.acquire(projectID)
			if err != nil {
				return editor.JudgeInput{}, nil, err
			}
			project, err := s.getProject(ctx, projectID)
			if err == nil {
				// The stage was free between the judgement and here: a cut the user saved or a Project that moved on is left to the user.
				var latest domain.EditTimelineVersion
				latest, err = s.editors.LatestEditTimeline(ctx, projectID, ver.BranchID)
				if err == nil && (latest.ID != ver.ID || project.State != domain.StateEditing) {
					err = ErrStageBusy
				}
			}
			var in editor.JudgeInput
			if err == nil {
				in, err = s.judgeInput(ctx, project, ver.BranchID, ver.Timeline)
			}
			if err != nil {
				release()
				return editor.JudgeInput{}, nil, err
			}
			return in, release, nil
		},
	})
}

// judgeInput is what the Editor Agent and the Editor Judge look at.
func (s *EditorService) judgeInput(ctx context.Context, project domain.Project, branchID string, tl domain.EditTimeline) (editor.JudgeInput, error) {
	brief, _, err := s.briefOptions(ctx, project.ID)
	if err != nil {
		return editor.JudgeInput{}, err
	}
	idx, err := s.shotIndex(ctx, project.ID, branchID)
	if err != nil {
		return editor.JudgeInput{}, err
	}
	facts, err := s.shotFacts(ctx, idx, tl)
	return editor.JudgeInput{Brief: brief, Template: project.ProductionTemplate, Timeline: tl, Shots: facts, Direction: editmeasure.Direction(ctx, s.styles, project.ID, s.tools, s.takes, s.assetPath, tl)}, err
}
