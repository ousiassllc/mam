// Package judgeguard keeps the verdicts of the Editor Judge actionable: an additional Shot it asks for is no longer than the video model
// can make, and when it keeps failing a cut for the same reason the user is asked whether to accept the findings and go on. It is a
// package of its own because service is at its size limit.
package judgeguard

import (
	"context"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/agent/editor"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/judgehistory"
)

// Guard looks at the verdicts of a series of Edit Timelines.
type Guard struct {
	db       *repository.DB
	editors  *repository.EditorRepository
	policies *repository.PolicyRepository
	maxClip  MaxClip
}

// MaxClip is the longest clip the video model of a Project can make, 0 when unknown (modelroute.MaxClip).
type MaxClip = func(ctx context.Context, projectID string) (float64, error)

// New returns a Guard on db. maxClip may be nil.
func New(db *repository.DB, policies *repository.PolicyRepository, maxClip MaxClip) *Guard {
	return &Guard{db: db, editors: repository.NewEditorRepository(db), policies: policies, maxClip: maxClip}
}

// Save stores the verdict on the Edit Timeline version, with every additional Shot it asks for shortened to the longest clip of the model.
func (g *Guard) Save(ctx context.Context, projectID, versionID string, verdict domain.EditorVerdict, findings []domain.EditorFinding) (domain.EditorJudgeResult, error) {
	if err := g.limit(ctx, projectID, findings); err != nil {
		return domain.EditorJudgeResult{}, err
	}
	return g.editors.SaveEditorJudge(ctx, versionID, verdict, findings)
}

func (g *Guard) limit(ctx context.Context, projectID string, findings []domain.EditorFinding) error {
	if g.maxClip == nil {
		return nil
	}
	longest, err := g.maxClip(ctx, projectID)
	if err != nil || longest <= 0 {
		return err
	}
	for _, f := range findings {
		if f.Need != nil {
			f.Need.DurationSeconds = min(f.Need.Seconds(), longest)
		}
	}
	return nil
}

// Approvals posts an Approval card at every Confirmation Level (*service.ChatService).
type Approvals interface {
	RequireApproval(ctx context.Context, projectID string, cp domain.Checkpoint, summary, refID string) error
}

// Ask puts the Rough Cut approval card up when the Judge is stuck on res, the stored verdict of ver; true: the user decides.
func (g *Guard) Ask(ctx context.Context, chat Approvals, ver domain.EditTimelineVersion, res domain.EditorJudgeResult) (bool, error) {
	card, err := g.card(ctx, ver, res)
	if err != nil || card == "" {
		return false, err
	}
	return true, chat.RequireApproval(ctx, ver.ProjectID, domain.CheckpointRoughCut, card, ver.ID)
}

// card is the text of the Approval card that asks the user to accept the findings of res, the stored verdict of ver: "" while the Judge is
// not stuck. A NEED_SHOT is stuck only once the Retry Policy allows no further Reshoot round: until then an additional Shot can fix it.
func (g *Guard) card(ctx context.Context, ver domain.EditTimelineVersion, res domain.EditorJudgeResult) (string, error) {
	if res.Verdict == domain.EditorPass {
		return "", nil
	}
	recent, err := judgehistory.Recent(ctx, g.db, ver.ProjectID, ver.BranchID, editor.StuckAfter)
	if err != nil || !editor.SameReason(recent) {
		return "", err
	}
	if res.Verdict == domain.EditorNeedShot {
		policy, err := g.policies.Get(ctx, ver.ProjectID)
		if err != nil {
			return "", err
		}
		rounds, err := g.editors.ReshootRounds(ctx, ver.ProjectID, ver.BranchID)
		if err != nil || policy.Effective().CanRetry(rounds, 0, 0, 0) == domain.RetryAllowed {
			return "", err
		}
	}
	return fmt.Sprintf("Editor Judge が同じ箇所の指摘で %d 回続けて合格を出していません。指摘を受け入れて、今の編集（%d クリップ / %.1f 秒）のまま音声制作に進みますか？\n"+
		"承認すると音声制作に進み、修正を依頼すると編集に戻ります。\n%s", editor.StuckAfter, len(ver.Timeline.Clips), ver.Timeline.Duration(), editor.DescribeFindings(res.Findings)), nil
}
