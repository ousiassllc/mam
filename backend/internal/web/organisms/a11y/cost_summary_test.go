package a11y_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/web/organisms"
)

// The budget meter is always the neutral accent bar (#1221): near the ceiling and at it are told by a sentence, from 80% and from 100%.
func TestCostSummaryPanel_TellsTheLimitInWords(t *testing.T) {
	ceiling := 100.0
	for name, tc := range map[string]struct {
		spent float64
		note  string
	}{
		"below 80%": {spent: 79.9},
		"from 80%":  {spent: 80, note: "上限に近づいています（80% 以上）。"},
		"from 100%": {spent: 100, note: "上限に達しました。"},
		"over":      {spent: 130, note: "上限に達しました。"},
	} {
		t.Run(name, func(t *testing.T) {
			html := renderHTML(t, organisms.CostSummaryPanel("p1", domain.CostSummary{
				Project:        domain.CostTotals{Estimated: tc.spent},
				ProjectCeiling: &ceiling,
			}))

			assert.Contains(t, html, `<progress class="h-1.5 w-full"`)
			assert.NotContains(t, html, "accent-")
			if tc.note == "" {
				assert.NotContains(t, html, "budget-meter-note")
				return
			}
			assert.Contains(t, html, `data-testid="budget-meter-note">`+tc.note+`<`)
		})
	}
}
