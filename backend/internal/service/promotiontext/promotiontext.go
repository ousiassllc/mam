// Package promotiontext words the approval card that proposes writing a Project note into the World State (spec/spec.md §9.4).
package promotiontext

import (
	"fmt"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/stateextractor"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// Card is the content of a promotion card: what would be written, and what is left out
// because it is LOCKed.
func Card(title string, world domain.WorldContext, p stateextractor.Promotion) string {
	var b strings.Builder
	fmt.Fprintf(&b, "メモ「%s」から、World State に反映できる項目を見つけました。承認すると World State に新しいバージョンが追加されます。", title)
	for _, c := range p.Proposed.Changes {
		b.WriteString("\n・" + Change(world, c))
	}
	if len(p.Conflicts.Changes) > 0 {
		b.WriteString("\nLOCK 中のため未反映:")
		for _, c := range p.Conflicts.Changes {
			b.WriteString("\n・" + Change(world, c))
		}
	}
	return b.String()
}

// Change is the line of one proposed change.
func Change(world domain.WorldContext, c domain.StateChange) string {
	return fmt.Sprintf("%s %s: %s → %s", entityName(world, c), c.Field, jsonText(c.From), jsonText(c.To))
}

func entityName(world domain.WorldContext, c domain.StateChange) string {
	switch c.Target {
	case domain.TargetCharacter:
		if ch, ok := world.Character(c.ID); ok {
			return ch.Name
		}
	case domain.TargetProduct:
		if p, ok := world.Product(c.ID); ok {
			return p.Name
		}
	case domain.TargetLocation:
		if l, ok := world.Location(c.ID); ok {
			return l.Name
		}
	}
	return string(c.Target)
}

func jsonText(raw []byte) string {
	text := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	if text == "" || text == "null" {
		return "（未設定）"
	}
	return text
}
