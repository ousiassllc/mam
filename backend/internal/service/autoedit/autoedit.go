// Package autoedit is the Re-edit loop of an AUTO Project (spec/requirements/functional.md UC-1): while the Editor Judge
// answers Re-edit, the Editor Agent acts on the findings and the new version is judged again, MaxRounds times at most.
// It is a package of its own because service is at its size limit.
package autoedit

import (
	"context"
	"fmt"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// MaxRounds is how many times the Editor Agent re-edits one Rough Cut by itself.
const MaxRounds = 2

// Store saves the re-edited timeline as the version after base (*repository.EditorRepository).
type Store interface {
	SaveEditTimeline(ctx context.Context, projectID, branchID, baseID string, tl domain.EditTimeline) (domain.EditTimelineVersion, error)
}

// Steps are what the loop needs of the editor service.
type Steps struct {
	// Judge runs the Editor Judge on the version; findings are nil unless the Project now waits for a Re-edit.
	Judge func(ctx context.Context, id string) (domain.EditTimelineVersion, []domain.EditorFinding, error)
	// Claim takes the editing stage of the Project and reads what the Editor Agent looks at.
	Claim func(ctx context.Context, ver domain.EditTimelineVersion) (editor.JudgeInput, func(), error)
	Agent *editor.Judge
	Store Store
	// Say tells the user in the chat.
	Say func(text string)
}

// Run judges the version id and re-edits it until the Editor Judge no longer asks for a Re-edit. When it cannot get
// there it says so and leaves the Project in EDITING for the user.
func Run(ctx context.Context, id string, s Steps) error {
	for round := 0; ; round++ {
		ver, findings, err := s.Judge(ctx, id)
		if err != nil || findings == nil {
			return err
		}
		if round == MaxRounds {
			s.Say(fmt.Sprintf("自動の再編集は %d 回までのため、ここで止めます。上の指摘を編集画面で直して、もう一度 Editor Judge を実行してください。", MaxRounds))
			return nil
		}
		next, notes, err := reedit(ctx, ver, findings, s)
		if err != nil {
			return err
		}
		if next == "" {
			s.Say("指摘は自動の再編集では直せませんでした。編集画面で直して、もう一度 Editor Judge を実行してください。")
			return nil
		}
		text := fmt.Sprintf("指摘に合わせて自動で再編集しました。Editor Judge をもう一度実行します（%d/%d 回目）。", round+1, MaxRounds)
		if len(notes) > 0 {
			text += "\n・" + strings.Join(notes, "\n・")
		}
		s.Say(text)
		id = next
	}
}

// reedit saves the re-edit of ver and returns its ID, "" when the Editor Agent found nothing to change, and the notes of
// the Editor Agent.
func reedit(ctx context.Context, ver domain.EditTimelineVersion, findings []domain.EditorFinding, s Steps) (string, []string, error) {
	in, release, err := s.Claim(ctx, ver)
	if err != nil {
		return "", nil, err
	}
	defer release()
	tl, notes, changed, err := s.Agent.Reedit(ctx, in, findings)
	if err != nil || !changed {
		return "", nil, err
	}
	next, err := s.Store.SaveEditTimeline(ctx, ver.ProjectID, ver.BranchID, ver.ID, tl)
	return next.ID, notes, err
}
