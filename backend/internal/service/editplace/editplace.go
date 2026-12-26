// Package editplace holds the small decisions of the editor service about where clips go and how a refused timeline is reported.
package editplace

import (
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// Insertion is where an additional Shot that follows the Shot anchor goes into a list of n
// clips: right after the anchor and the additional Shots already placed there (the end when the
// anchor is not in the list).
func Insertion(n int, shotAt func(i int) string, anchor string, placed map[string]bool) int {
	at := n
	for i := range n {
		if shotAt(i) == anchor {
			at = i + 1
		}
	}
	for at < n && placed[shotAt(at)] {
		at++
	}
	return at
}

// Round is the additional Shots one Reshoot round of a trunk ("") / Branch asked for.
type Round struct {
	Branch string
	Reqs   []domain.ReshootRequest
}

// Rounds groups requests by round, in the order they were asked.
func Rounds(pending []domain.ReshootRequest) []Round {
	type key struct {
		branch string
		number int
	}
	index := map[key]int{}
	var rounds []Round
	for _, r := range pending {
		k := key{r.BranchID, r.Round}
		i, seen := index[k]
		if !seen {
			i = len(rounds)
			index[k] = i
			rounds = append(rounds, Round{Branch: r.BranchID})
		}
		rounds[i].Reqs = append(rounds[i].Reqs, r)
	}
	return rounds
}

// Message is the message of an invalid timeline without its sentinel prefix.
func Message(err error) string {
	return strings.TrimPrefix(err.Error(), domain.ErrInvalidTimeline.Error()+": ")
}
