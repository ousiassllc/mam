package service

import (
	"context"
	"errors"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/approvalack"
	"github.com/ousiassllc/mam/backend/internal/service/chatops/secretguard"
)

func (s *ChatService) planApprovalReply(ctx context.Context, project domain.Project, card, user domain.ChatMessage) (repository.Turn, error) {
	decision := DecisionRequestChanges
	if approvalack.IsApproval(user.Content) {
		decision = DecisionApprove
	}
	return s.approvalTurn(ctx, project, card, decision, user)
}

// approvalTurn builds the turn that records the user's answer to card. The answer to a generation card of v0.1.34 that has no record is worded as such.
func (s *ChatService) approvalTurn(ctx context.Context, project domain.Project, card domain.ChatMessage, decision Decision, user domain.ChatMessage) (repository.Turn, error) {
	unrecorded, err := s.genApprovals.Unrecorded(ctx, project.ID, card)
	if err != nil {
		return repository.Turn{}, err
	}
	status, ack := domain.ApprovalApproved, approvalack.Approved(card, project.Mode, unrecorded)
	if decision == DecisionRequestChanges {
		status, ack = domain.ApprovalChangesRequested, approvalack.ChangesRequested(card, project.Mode, unrecorded)
	}
	turn := repository.Turn{
		ProjectID: project.ID, Approval: &repository.ApprovalUpdate{MessageID: card.ID, Status: status},
		Messages: []domain.ChatMessage{user, assistantText(ack)},
	}
	if status == domain.ApprovalApproved && project.Mode == domain.ModeAuto && card.RefType == domain.CheckpointFinal.RefType() {
		s.approvedFinals.Store(project.ID, card.ID)
	}
	if card.IsBlockingApproval() {
		next := approvalack.ResumeState(card, decision == DecisionApprove)
		turn.ResumeState = &next
		if decision == DecisionRequestChanges {
			turn.CheckpointChanges = true
		}
	}
	err = s.settlePromotion(ctx, card, &turn) // settlePromotion fills turn: read it after the call
	return turn, err
}

// RespondApproval answers an Approval card with a button (POST /projects/:id/approvals/:messageId).
// The card is answered exactly once (ErrConflict otherwise). The Project leaves
// AWAITING_APPROVAL only when this was the last blocking card; Notes promotion cards
// never change the state. It returns the updated card.
func (s *ChatService) RespondApproval(ctx context.Context, projectID, messageID string, decision Decision, comment string) (domain.Project, domain.ThreadMessage, error) {
	if decision != DecisionApprove && decision != DecisionRequestChanges {
		return domain.Project{}, domain.ThreadMessage{}, invalid("decision", "approve または request_changes を指定してください")
	}
	comment = strings.TrimSpace(comment)
	if err := validateMessage(comment, true); err != nil {
		return domain.Project{}, domain.ThreadMessage{}, err
	}
	comment, _ = secretguard.Redact(comment) // an API key is never kept in the thread (#1140); the decision itself stands
	project, err := s.getProject(ctx, projectID)
	if err != nil {
		return domain.Project{}, domain.ThreadMessage{}, err
	}
	card, err := s.chat.Get(ctx, projectID, messageID)
	if err != nil {
		return domain.Project{}, domain.ThreadMessage{}, notFound(err)
	}
	if card.Kind != domain.KindApproval {
		return domain.Project{}, domain.ThreadMessage{}, invalid("message", "承認カードではありません")
	}
	if card.ApprovalStatus != domain.ApprovalPending {
		return domain.Project{}, domain.ThreadMessage{}, ErrConflict
	}

	text := "承認しました。"
	if decision == DecisionRequestChanges {
		text = "修正を依頼しました。"
		if comment != "" {
			text = "修正を依頼: " + comment
		}
	} else if comment != "" {
		text = "承認しました。" + comment
	}
	turn, err := s.approvalTurn(ctx, project, card, decision, userText(text, card.ID, nil))
	if err != nil {
		return domain.Project{}, domain.ThreadMessage{}, err
	}
	turn.Messages = assignIDs(turn.Messages)
	if err := s.commit(ctx, turn); err != nil {
		return domain.Project{}, domain.ThreadMessage{}, err
	}
	s.kick(ctx, projectID)
	s.hub.Publish(projectID, Event{Type: EventCardUpdated, MessageID: card.ID})
	return s.Card(ctx, projectID, card.ID)
}

// settlePromotion carries out the answer of a Notes promotion card (F-31): approving writes the
// proposal into the World State, requesting changes rejects it. The AI's answer in turn is replaced
// by what happened. A replan proposal card (#1306) is carried out the same way. Other cards are left alone.
func (s *ChatService) settlePromotion(ctx context.Context, card domain.ChatMessage, turn *repository.Turn) error {
	decision := DecisionRequestChanges
	if turn.Approval != nil && turn.Approval.Status == domain.ApprovalApproved {
		decision = DecisionApprove
	}
	var (
		answer string
		err    error
	)
	switch {
	case card.RefType == domain.RefNotePromotion:
		answer, err = s.notes.settlePromotion(ctx, card, decision)
	case card.RefType == domain.RefReplan && s.replans != nil:
		if answer, err = s.replans.Settle(ctx, card.RefID, decision == DecisionApprove); errors.Is(err, repository.ErrConflict) {
			err = ErrConflict
		}
	default:
		return nil
	}
	if err != nil {
		return err
	}
	last := len(turn.Messages) - 1
	turn.Messages[last].Content = answer
	return nil
}

// RequestApproval posts the Approval card of a checkpoint when the Confirmation Level
// asks for one (F-03) and holds the Project in AWAITING_APPROVAL until it is answered.
// summary describes the artifact; refID identifies it (script version, scene, ...).
// It reports whether a card was posted: false means the level lets the pipeline continue.
func (s *ChatService) RequestApproval(ctx context.Context, projectID string, cp domain.Checkpoint, summary, refID string) (bool, error) {
	if !cp.Valid() {
		return false, invalid("checkpoint", "確認ポイントが正しくありません: %s", cp)
	}
	project, err := s.getProject(ctx, projectID)
	if err != nil {
		return false, err
	}
	if !project.ConfirmationLevel.RequiresApproval(cp, project.CustomCheckpoints) {
		return false, nil
	}
	return true, s.RequireApproval(ctx, projectID, cp, summary, refID)
}

// RequireApproval posts the Approval card at every Confirmation Level: a decision the AI cannot make.
func (s *ChatService) RequireApproval(ctx context.Context, projectID string, cp domain.Checkpoint, summary, refID string) error {
	return s.postBlocking(ctx, projectID, domain.ChatMessage{
		Role: domain.RoleAssistant, Kind: domain.KindApproval, Content: summary,
		RefType: cp.RefType(), RefID: refID, ApprovalStatus: domain.ApprovalPending,
	})
}

// Supersede settles a generation approval card of v0.1.34 that is still pending, now that AUTO starts without asking (spec/spec.md §4.3): the system posts
// notice (no message of the user is made up), marks the card approved and returns the Project from AWAITING_APPROVAL. false: the card was answered meanwhile.
func (s *ChatService) Supersede(ctx context.Context, projectID, cardID, notice string) (bool, error) {
	card, err := s.chat.Get(ctx, projectID, cardID)
	if err != nil {
		return false, notFound(err)
	}
	if card.Kind != domain.KindApproval || card.ApprovalStatus != domain.ApprovalPending {
		return false, nil
	}
	turn, err := s.approvalTurn(ctx, domain.Project{ID: projectID}, card, DecisionApprove, domain.ChatMessage{})
	if err != nil {
		return false, err
	}
	turn.Messages = assignIDs([]domain.ChatMessage{assistantText(notice)})
	if err := s.commit(ctx, turn); errors.Is(err, ErrConflict) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	s.hub.Publish(projectID, Event{Type: EventCardUpdated, MessageID: cardID})
	return true, nil
}

// RaiseEscalation asks the user for a decision the AI cannot make (Retry Policy limit
// reached, ...). It is posted at every Confirmation Level, including FULL AUTO.
func (s *ChatService) RaiseEscalation(ctx context.Context, projectID, text string, options []string, shotID string) error {
	return s.RaiseEscalationCard(ctx, projectID, domain.CardBody{Text: text, Options: options}, shotID)
}

// RaiseEscalationCard is RaiseEscalation for a card whose buttons carry what they do (domain.CardBody.OptionActions): the answer that picks one is carried out
// by the chat (answerEscalation), not only noted.
func (s *ChatService) RaiseEscalationCard(ctx context.Context, projectID string, body domain.CardBody, shotID string) error {
	if strings.TrimSpace(body.Text) == "" {
		return invalid("text", "相談内容が空です")
	}
	project, err := s.getProject(ctx, projectID)
	if err != nil {
		return err
	}
	blocks := project.State.EscalationBlocks()
	card := domain.ChatMessage{
		Role: domain.RoleAssistant, Kind: domain.KindEscalation,
		Content: domain.EncodeCardBody(withBlocking(body, blocks)),
	}
	if shotID != "" {
		card.RefType, card.RefID = domain.RefShot, shotID
	}
	if !blocks {
		// A Repair of a Shot can end in an Escalation while the Project is past that stage (AUDIO /
		// READY / EXPORTED): the card is posted, but the Project keeps its state, as the Core State
		// Machine has no move from there to AWAITING_APPROVAL. The card is marked non-blocking, so
		// that it neither keeps a later approval from resuming the Project nor sends it to REPAIRING
		// when it is answered.
		return s.commit(ctx, repository.Turn{ProjectID: projectID, Messages: assignIDs([]domain.ChatMessage{card})})
	}
	return s.postBlocking(ctx, projectID, card)
}

// withBlocking marks the card non-blocking when the Project is in a state an Escalation does not hold.
func withBlocking(body domain.CardBody, blocks bool) domain.CardBody {
	body.NonBlocking = !blocks
	return body
}

func (s *ChatService) postBlocking(ctx context.Context, projectID string, card domain.ChatMessage) error {
	state := domain.StateAwaitingApproval
	return s.commit(ctx, repository.Turn{ProjectID: projectID, Messages: assignIDs([]domain.ChatMessage{card}), State: &state})
}

// Announce posts an AI message that does not block the Project: plain text, or a
// Question, Keyframe, Take or Progress card.
func (s *ChatService) Announce(ctx context.Context, projectID string, m domain.ChatMessage) error {
	switch m.Kind {
	case domain.KindText, domain.KindQuestion:
	case domain.KindKeyframe:
		m.RefType = domain.RefAsset
	case domain.KindTake:
		m.RefType = domain.RefTake
	case domain.KindProgress:
		m.RefType = domain.RefJob
	default:
		return invalid("kind", "%s カードは RequestApproval / RaiseEscalation で投稿してください", m.Kind)
	}
	if m.Kind != domain.KindText && m.Kind != domain.KindQuestion && m.RefID == "" {
		return invalid("ref_id", "%s カードには参照先が必要です", m.Kind)
	}
	m.Role = domain.RoleAssistant
	m.ApprovalStatus = ""
	return s.commit(ctx, repository.Turn{ProjectID: projectID, Messages: assignIDs([]domain.ChatMessage{m})})
}
