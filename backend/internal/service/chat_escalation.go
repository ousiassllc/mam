package service

import (
	"context"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/approvalack"
	"github.com/ousiassllc/mam/backend/internal/service/chatops"
)

// escalationDone opens the answer to an Escalation whose choice was carried out.
const escalationDone = "判断を受け付けて、実行しました。\n"

// answerEscalation carries out the operation of the button a reply to an Escalation picks (CardBody.OptionActions), and returns what to tell; picked is false when
// the reply is none of the buttons (or they carry no operation), and the Escalation is only noted, as before. The "adopt the best Take" choice of a Repair Escalation
// (domain.OptionAdoptBestTake), picked or said in words (approvalack.AsksBestTake), selects the AI Pick of its Shot. An operation that cannot run (an error, or a reason the user
// can act on, as a ValidationError) answers nothing: the caller records no reply, so the card stays open.
func (s *ChatService) answerEscalation(ctx context.Context, project domain.Project, card domain.ChatMessage, reply string) (text string, picked bool, err error) {
	body := domain.DecodeCardBody(card.Content)
	if card.RefType == domain.RefShot && slices.Contains(body.Options, domain.OptionAdoptBestTake) && approvalack.AsksBestTake(reply) {
		done, err := s.adoptAIPick(ctx, card.RefID)
		if err != nil {
			return "", false, err
		}
		return escalationDone + done, true, nil
	}
	action, ok := chatops.ActionOf(body, reply)
	if !ok {
		return "", false, nil
	}
	done, err := s.director.applyAction(ctx, project, action)
	if err != nil {
		return "", false, err
	}
	if done.failed {
		// the button was picked but its operation could not run: the reason is the error, never an "executed" answer; nothing is recorded, so the card stays open to be
		// answered again and the Project keeps its state
		return "", false, invalid("message", "%s", done.text)
	}
	return escalationDone + done.text, true, nil
}
