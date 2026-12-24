// Package repairmemory sums up the past repairs of a Project by their outcome, so that the next
// prompt and the next repair can use what worked and avoid what did not.
package repairmemory

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// maxLines and maxInstructions bound what goes into a prompt.
const (
	maxLines        = 12
	maxInstructions = 5
)

type key struct {
	issue  string
	action domain.RepairAction
}

type tally struct {
	key
	worked, failed         int
	workedWith, failedWith []string
}

// Text sums up the attempts, newest first, as lines of a prompt: per Issue type and strategy how often
// the next Take was free of the Issue and how often it still had it. It is "" without any attempt at
// an Issue of at least medium severity.
func Text(attempts []domain.RepairAttempt) string {
	var order []*tally
	byKey := map[key]*tally{}
	for _, a := range attempts {
		after := map[string]bool{}
		for _, is := range a.After {
			after[is.Type] = true
		}
		seen := map[string]bool{}
		for _, is := range a.Before {
			if is.Severity.Rank() < domain.SeverityMedium.Rank() || seen[is.Type] {
				continue
			}
			seen[is.Type] = true
			k := key{is.Type, a.Action}
			t := byKey[k]
			if t == nil {
				t = &tally{key: k}
				byKey[k], order = t, append(order, t)
			}
			if after[is.Type] {
				t.failed++
				t.failedWith = add(t.failedWith, a.Instructions)
			} else {
				t.worked++
				t.workedWith = add(t.workedWith, a.Instructions)
			}
		}
	}
	// The most often tried first; among equals the newer one (the input order).
	slices.SortStableFunc(order, func(a, b *tally) int { return cmp.Compare(b.worked+b.failed, a.worked+a.failed) })
	var b strings.Builder
	for _, t := range order[:min(len(order), maxLines)] {
		fmt.Fprintf(&b, "- %s: %s fixed it %d time(s), failed %d time(s)", t.issue, t.action, t.worked, t.failed)
		if len(t.workedWith) > 0 {
			b.WriteString("; worked with: " + strings.Join(t.workedWith, ", "))
		}
		if len(t.failedWith) > 0 {
			b.WriteString("; did not work with: " + strings.Join(t.failedWith, ", "))
		}
		b.WriteByte('\n')
	}
	return b.String()
}

func add(list, more []string) []string {
	for _, s := range more {
		if len(list) < maxInstructions && !slices.Contains(list, s) {
			list = append(list, s)
		}
	}
	return list
}
