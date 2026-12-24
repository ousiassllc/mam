// Package approvallabel is the words of an Approval card.
package approvallabel

import (
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
)

// Label names what the approval card asks to confirm.
func Label(m domain.ChatMessage) string {
	if m.RefType == domain.RefNotePromotion {
		return "World State への反映の提案"
	}
	if m.RefType == domain.RefReplan {
		return "後続カットの修正案"
	}
	if cp, ok := domain.CheckpointForRefType(m.RefType); ok {
		return "確認: " + cp.Label()
	}
	return "確認"
}

// Badge is the tone and the words of the answer the card got.
func Badge(s domain.ApprovalStatus) (atoms.BadgeTone, string) {
	switch s {
	case domain.ApprovalApproved:
		return atoms.BadgeOK, "承認済み"
	case domain.ApprovalChangesRequested:
		return atoms.BadgeWarn, "修正依頼済み"
	}
	return atoms.BadgeInfo, "確認待ち"
}
