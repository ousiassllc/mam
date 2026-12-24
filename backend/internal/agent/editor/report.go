package editor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// StuckAfter is how many verdicts in a row may fail for the same reason before the user is asked to decide.
const StuckAfter = 3

// SameReason tells whether the results (newest first) are StuckAfter or more verdicts in a row that did not pass and all complain about
// one same place of the cut (a clip, or the timeline as a whole). The place and not the wording is compared: a model words it anew.
func SameReason(results []domain.EditorJudgeResult) bool {
	if len(results) < StuckAfter {
		return false
	}
	results = results[:StuckAfter]
	if slices.ContainsFunc(results, func(r domain.EditorJudgeResult) bool { return r.Verdict == domain.EditorPass }) {
		return false
	}
	return slices.ContainsFunc(results[0].Findings, func(f domain.EditorFinding) bool {
		return !slices.ContainsFunc(results[1:], func(r domain.EditorJudgeResult) bool {
			return !slices.ContainsFunc(r.Findings, func(o domain.EditorFinding) bool { return o.ClipIndex == f.ClipIndex })
		})
	})
}

// DescribeFindings lists the findings for the chat, one line each.
func DescribeFindings(findings []domain.EditorFinding) string {
	lines := make([]string, len(findings))
	for i, f := range findings {
		where := "全体"
		if f.ClipIndex > 0 {
			where = fmt.Sprintf("クリップ %d", f.ClipIndex)
		}
		lines[i] = fmt.Sprintf("・%s: %s → %s", where, f.Issue, f.Action)
	}
	return strings.Join(lines, "\n")
}
