// Package endcard makes the last clip of a Rough Cut the closing card: product, price, call to action and logo.
package endcard

import (
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// The price appears first and the call to action follows. Both delays shrink with a short clip, so that each one
// starts within it.
const (
	priceDelay = 0.3 // seconds, at most priceShare of the clip
	priceShare = 0.1
	ctaGap     = 0.6 // seconds after the price, at most ctaShare of the clip
	ctaShare   = 0.3
)

// Apply lays the last clip of tl out as the end card, changing tl.Clips in place, and returns notes on what it did.
// skip(i) leaves clip i alone, and so does a layout set by hand; texts set by hand are not moved. Without animate the
// price and the call to action still follow each other, but appear at once. Only the product and short video templates
// close on a card.
func Apply(tl *domain.EditTimeline, template domain.ProductionTemplate, animate bool, skip func(i int) bool) []string {
	last := len(tl.Clips) - 1
	if template != domain.TemplateProductCM && template != domain.TemplateSNSShort || last < 0 || skip(last) || tl.Clips[last].Manual.Layout ||
		// The user already made another clip the card.
		slices.ContainsFunc(tl.Clips, func(c domain.EditClip) bool { return c.EndCard && c.Manual.Layout }) {
		return nil
	}
	c := &tl.Clips[last]
	c.EndCard = true
	if !c.Manual.Texts {
		c.Texts = Arrange(c.Texts, c.Length(), animate)
	}
	return []string{fmt.Sprintf("クリップ %d をエンドカードにした（商品名・PR は上、価格 → CTA の順に下）", last+1)}
}

// Arrange is a copy of the texts of an end card of length seconds: the product name and the PR mark at the top, the
// price and then the call to action entering at the bottom, the price stacked above it. Other texts stay as they are.
func Arrange(texts []textel.Element, length float64, animate bool) []textel.Element {
	out := slices.Clone(texts)
	price := min(priceDelay, length*priceShare)
	cta := price
	if slices.ContainsFunc(out, func(e textel.Element) bool { return e.Role == textel.RolePrice }) {
		cta += min(ctaGap, length*ctaShare)
	}
	enter := func(e *textel.Element, start float64, animation textel.Animation) {
		// It stays to the end of the clip.
		e.Position, e.Start, e.Duration = textel.PositionBottom, start, 0
		switch {
		case !animate:
			e.Animation = ""
		case e.Animation == "":
			e.Animation = animation
		}
	}
	for i := range out {
		switch e := &out[i]; e.Role {
		case textel.RoleProductName, textel.RolePR:
			e.Position = textel.PositionTop
		case textel.RolePrice:
			enter(e, price, textel.AnimationPop)
		case textel.RoleCTA:
			enter(e, cta, textel.AnimationSlideUp)
		}
	}
	// The last element of a position is the lowest.
	slices.SortStableFunc(out, func(a, b textel.Element) int { return bottomRank(a.Role) - bottomRank(b.Role) })
	return out
}

func bottomRank(r textel.Role) int {
	switch r {
	case textel.RolePrice:
		return 1
	case textel.RoleCTA:
		return 2
	}
	return 0
}
