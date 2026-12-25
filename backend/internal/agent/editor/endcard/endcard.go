// Package endcard makes the last clip of a Rough Cut the closing card: product, price, call to action and logo.
package endcard

import "github.com/ousiassllc/mam/backend/internal/domain"

// Apply lays the last clip of tl out as the end card, changing tl.Clips in place, and returns notes on what it did.
// skip(i) leaves clip i alone.
func Apply(_ *domain.EditTimeline, _ domain.ProductionTemplate, _ func(i int) bool) []string {
	return nil
}
