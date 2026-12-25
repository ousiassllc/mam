package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/chatops/secretguard"
)

// DirectorCommandResult is what a direction did.
type DirectorCommandResult struct {
	Inspector Inspector
	// Started is true when a regeneration was queued (HTTP 202).
	Started bool
}

// DirectorCommand carries out a natural language direction for a Shot whose target is known
// (POST /shots/:id/director-command). The message and the result are recorded in the thread. It
// fails with ErrLocked, and does nothing, when the direction changes a LOCKed parameter.
func (s *DirectorService) DirectorCommand(ctx context.Context, shotID, message string) (DirectorCommandResult, error) {
	message = strings.TrimSpace(message)
	if err := validateMessage(message, false); err != nil {
		return DirectorCommandResult{}, invalid("content", "指示を入力してください（%d 文字以内）", domain.MaxMessageRunes)
	}
	// A second direction for a Shot (a double click, a second tab) while one is being carried out would pay for another Interpreter call and run it twice.
	key := "director-command\x00" + shotID // answering also holds Shot IDs: the prefix keeps the keys apart
	if _, busy := s.answering.LoadOrStore(key, struct{}{}); busy {
		return DirectorCommandResult{}, ErrConflict
	}
	defer s.answering.Delete(key)
	ref, err := s.gens.GetShot(ctx, shotID)
	if err != nil {
		return DirectorCommandResult{}, notFound(err)
	}
	if hidden, found := secretguard.Redact(message); found {
		// an API key is never read by the Interpreter (an LLM) nor kept in the thread (#1140); the refusal is recorded whatever happened to ctx, as a failed direction's notice is
		if err := s.commitMessages(context.WithoutCancel(ctx), ref.ProjectID, secretRefusal(hidden, false)); err != nil {
			return DirectorCommandResult{}, err
		}
		view, err := s.Inspector(ctx, shotID)
		return DirectorCommandResult{Inspector: view}, err
	}
	if s.interpreter == nil {
		return DirectorCommandResult{}, ErrUnavailable
	}
	project, err := s.getProject(ctx, ref.ProjectID)
	if err != nil {
		return DirectorCommandResult{}, err
	}
	shots, err := s.gens.StoryShots(ctx, ref.ProjectID, ref.Scene.BranchID)
	if err != nil {
		return DirectorCommandResult{}, err
	}
	cmd, err := s.interpret(ctx, ref.ProjectID, message, shots, &ref)
	if err != nil {
		return DirectorCommandResult{}, interpretError(err)
	}
	locks, err := s.locks.ShotLocks(ctx, shotID)
	if err != nil {
		return DirectorCommandResult{}, err
	}
	if err := lockedRegeneration(locks, cmd.Operations); err != nil {
		return DirectorCommandResult{}, err // nothing is recorded or done
	}
	if err := s.refuseBrand(ctx, project.ID, message, cmd); err != nil {
		return DirectorCommandResult{}, err // a LOCK brand violation is 403; nothing is recorded or queued
	}
	// The direction is committed before execute: execute announces the progress card, which a chat that
	// is open shows at once and then asks only for what comes after it (`after`), so a direction
	// committed later would never reach it.
	user := assignIDs([]domain.ChatMessage{userText(message, "", nil)})
	if err := s.commitMessages(ctx, project.ID, user); err != nil {
		return DirectorCommandResult{}, err
	}
	res, err := s.execute(ctx, project, &ref, cmd, message, true)
	if err != nil {
		return DirectorCommandResult{}, s.reportCommandFailure(ctx, project.ID, user[0].ID, res, err)
	}
	// The direction was carried out (a regeneration may be queued and paid for): its answer is recorded
	// whatever happened to the request since (a closed client), as the failure notice is, so that a retry
	// does not run it a second time for want of seeing it in the thread.
	if err := s.commitMessages(context.WithoutCancel(ctx), project.ID, assignIDs(res.messages())); err != nil {
		return DirectorCommandResult{}, err
	}
	view, err := s.Inspector(ctx, shotID)
	return DirectorCommandResult{Inspector: view, Started: res.started}, err
}

// reportCommandFailure answers a direction that failed after it was recorded (a Planner spec that
// breaks a LOCK Brand constraint, an unexpected error), so that the thread does not end with the
// director's words alone. What was done before the failure is told too. The error is still returned
// to the caller. A failure to record the answer is only logged. The cause is logged here with the project_id and the message_id of the direction (#1107) and returned,
// so that a caller returns it as `return s.reportCommandFailure(...)`.
func (s *DirectorService) reportCommandFailure(ctx context.Context, projectID, messageID string, done outcome, cause error) error {
	s.logger.Error("director command failed", "project_id", projectID, "message_id", messageID, "err", cause)
	reason := commandFailureReason(cause)
	lines := append(slices.Clone(done.lines), "指示を実行できませんでした: "+reason)
	msg := assignIDs([]domain.ChatMessage{assistantText(strings.Join(lines, "\n"))})
	// The request may be the very thing that ended (a closed client): the notice is recorded anyway.
	if err := s.commitMessages(context.WithoutCancel(ctx), projectID, msg); err != nil {
		s.logger.Error("post director command failure notice failed", "project_id", projectID, "message_id", messageID, "err", err)
	}
	return cause
}

// commandFailureReason is the one line the thread gives for why a direction (or the reading of it)
// failed: the same classification the HTTP layer gives the status of. The errors of the service
// layer (a feature that is not set up, invalid input, a state that changed) are told here; the
// failures of the generation pipeline and the models are told by generation.FailureReason, and
// what is neither is an internal error (logged by whoever returns it).
func commandFailureReason(err error) string {
	var (
		ai       *AIError
		invalid  *ValidationError
		conflict *ConflictError
	)
	switch {
	case errors.As(err, &ai):
		return ai.Reason
	case errors.Is(err, ErrLocked):
		return "LOCK されているパラメータを変える指示のため実行しませんでした"
	case errors.As(err, &invalid):
		return invalid.Message
	case errors.Is(err, ErrUnavailable):
		return "この操作に必要な機能が有効になっていません（API キーと設定を確認してください）"
	case errors.As(err, &conflict):
		return conflict.Message
	case errors.Is(err, ErrNotFound):
		return "対象が見つかりません"
	case errors.Is(err, ErrBusy):
		return "この Shot はすでに生成中です"
	case errors.Is(err, ErrStageBusy):
		return "別の編集処理が実行中です。終わってからやり直してください"
	case errors.Is(err, ErrJudgeBusy):
		return "この Take はすでに Judge 中です"
	case errors.Is(err, ErrNotJudged):
		return "この Take はまだ Judge されていません。Judge が終わってから指示してください"
	case errors.Is(err, ErrAccepted):
		return "この Take は Judge に合格しているため Repair は不要です"
	case errors.Is(err, ErrConflict):
		return "状態が変わっています。画面を更新してください"
	}
	return generation.FailureReason(err) // includes the budget and the Brand violations
}

func (s *DirectorService) commitMessages(ctx context.Context, projectID string, msgs []domain.ChatMessage) error {
	if err := s.projects.Apply(ctx, repository.Turn{ProjectID: projectID, Messages: msgs}); err != nil {
		return notFound(err)
	}
	s.publishCreated(projectID, msgs)
	return nil
}

// Fork makes count Branches at the Shot for a direction of the chat ("このカットから別展開を3つ作って")
// and reports what happened, one line per Branch. directions are the developments the user named;
// the AI proposes the rest (the NEXT candidates of Continue). With generation configured every
// Branch gets its first Shot planned and generated (one the AI could propose no development for is
// left to its own choice); without it the Branches are made empty. count is capped at domain.MaxBranchesPerRequest.
func (s *BranchService) Fork(ctx context.Context, ref repository.ShotRef, typ domain.BranchPointType, count int, directions []string) ([]string, error) {
	count = min(max(count, 1), domain.MaxBranchesPerRequest)
	if !typ.Valid() {
		typ = domain.BranchAtShot
	}
	directions = append([]string{}, directions[:min(len(directions), count)]...)
	for i := range directions {
		directions[i] = clipInstruction(directions[i]) // the chat's text is not a form field: cut, as the single-Shot commands do
	}
	if len(directions) < count && s.canContinue() {
		// the Branches continue from the fork: the Shot proposed from is the last one at or before it, and
		// later Shots of the series are not part of their story
		in, err := s.continues.branchInput(ctx, ref, typ, ref.Scene.BranchID)
		if err != nil {
			return nil, err
		}
		proposal, err := s.continues.agent.Propose(ctx, in)
		if err != nil {
			return nil, aiError(err)
		}
		for _, c := range proposal.Candidates {
			if len(directions) == count {
				break
			}
			directions = append(directions, clipInstruction(c))
		}
	}
	if s.canContinue() {
		// the directions the AI proposed too: a forbidden one stops the request before the first Branch
		if err := s.checkDirections(ctx, ref.ProjectID, directions...); err != nil {
			return nil, err
		}
	}
	var lines []string
	for i := range count {
		in := BranchInput{PointType: typ}
		if i < len(directions) {
			if s.canContinue() {
				in.Direction = directions[i]
			} else {
				in.Name = domain.TruncateBranchName(directions[i]) // nothing can be generated: the direction only names the Branch (cut to length like a Direction)
			}
		}
		d, err := s.create(ctx, ref.Shot.ID, in, s.canContinue())
		if err != nil {
			line, fatal := forkFailure(err)
			if fatal != nil {
				return lines, fatal
			}
			lines = append(lines, line)
			continue
		}
		lines = append(lines, forkLine(d))
	}
	return lines, nil
}

// checkDirections returns ErrBrandViolation when a direction contains a forbidden expression of a
// LOCK Brand constraint (spec §23: before anything is generated or made).
func (s *BranchService) checkDirections(ctx context.Context, projectID string, directions ...string) error {
	return checkBrandTexts(ctx, s.brands, projectID, directions...)
}

func forkLine(d BranchDetail) string {
	line := fmt.Sprintf("Branch「%s」を %s から作成しました。", d.Branch.Name, d.Branch.PointText())
	if d.Started {
		return line + "最初の Shot の生成を始めました。"
	}
	return line
}

// forkFailure turns an error of one Branch into a line for the thread, or returns it as fatal when
// the user cannot act on it.
func forkFailure(err error) (string, error) {
	var ai *AIError
	switch {
	case errors.As(err, &ai):
		return ai.Reason, nil
	case errors.Is(err, ErrBudgetExceeded):
		return "予算上限を超えるため、Branch の最初の Shot は生成しませんでした（Branch は作成済みです）。", nil
	case errors.Is(err, ErrBusy), errors.Is(err, ErrUnavailable):
		return "Branch の最初の Shot を生成できませんでした（Branch は作成済みです）。", nil
	}
	return "", err
}
