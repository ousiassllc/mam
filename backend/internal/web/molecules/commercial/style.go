package commercial

import (
	"github.com/ousiassllc/mam/backend/internal/domain/modellicense"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
)

// filterOptions are the choices of the filter, in the order they are shown.
func filterOptions() []modellicense.Filter { return modellicense.Filters() }

// noteClass is the box of a Note: red for 商用NG, amber with an edge for the others (the colours of the meanings, color-rules.md).
func noteClass(v View) string {
	base := "flex flex-col gap-1 rounded-md border p-2 text-sm break-words "
	if v.Level == modellicense.No {
		return base + "border-danger/40 bg-danger/10 text-danger"
	}
	return base + "border-warning/40 bg-warning/10 text-warning-on-soft"
}

// noteIconClass keeps the icon of an amber Note on --warning, its words being --warning-on-soft; a red one inherits --danger.
func noteIconClass(v View) string {
	base := "mr-1 inline size-icon-sm align-text-bottom"
	if v.Level == modellicense.No {
		return base
	}
	return base + " text-warning"
}

func noteIcon(v View) atoms.IconName {
	switch v.Level {
	case modellicense.Conditional:
		return atoms.IconBadgeAlert
	case modellicense.No:
		return atoms.IconBan
	}
	return atoms.IconBadgeHelp
}
