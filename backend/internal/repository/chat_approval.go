package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// LatestApprovalCard returns the newest approval card of the Project that points at the artifact (ref_type, ref_id), or nil
// when none was posted. Newest is rowid, the order this instance issued the rows in: an imported card keeps the ID of its bundle.
func (r *ChatRepository) LatestApprovalCard(ctx context.Context, projectID, refType, refID string) (*domain.ChatMessage, error) {
	m, err := scanMessage(r.db.Reader().QueryRowContext(ctx, messageSelect+`
		WHERE project_id = ? AND kind = 'approval' AND ref_type = ? AND ref_id = ? ORDER BY rowid DESC LIMIT 1`,
		projectID, refType, refID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get approval card: %w", err)
	}
	return &m, nil
}

// LatestUserReply returns the text of the newest (by rowid, see List) user message that replies to the message,
// or "" when nobody replied.
func (r *ChatRepository) LatestUserReply(ctx context.Context, projectID, messageID string) (string, error) {
	var content string
	err := r.db.Reader().QueryRowContext(ctx,
		`SELECT content FROM chat_message WHERE project_id = ? AND reply_to_message_id = ? AND role = 'user' ORDER BY rowid DESC LIMIT 1`,
		projectID, messageID).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get reply: %w", err)
	}
	return content, nil
}

// noBlockingCard is true for a project row without an unanswered approval card or
// escalation card. An escalation is answered by any reply to it; one posted without holding the
// Project (CardBody.NonBlocking) never blocks.
const noBlockingCard = `NOT EXISTS (
	SELECT 1 FROM chat_message m WHERE m.project_id = project.id AND (
		(m.kind = 'approval' AND m.approval_status = 'pending' AND COALESCE(m.ref_type, '') NOT IN ('note_promotion', 'replan_proposal'))
		OR (m.kind = 'escalation'
			AND COALESCE(CASE WHEN json_valid(m.content) THEN json_extract(m.content, '$.non_blocking') END, 0) = 0
			AND NOT EXISTS (SELECT 1 FROM chat_message r WHERE r.reply_to_message_id = m.id))))`
