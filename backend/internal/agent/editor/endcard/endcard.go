// Package endcard makes the last clip of a Rough Cut the closing card: product, price, call to action and logo.
package endcard

import (
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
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

// Apply lays out the end card of tl, changing tl.Clips in place, and returns notes on what it did. The card is the clip
// that is one already (the user made or kept it so), else the last clip, unless the user took the card off it. skip(i)
// leaves clip i alone; texts set by hand are not moved. Without animate the price and the call to action still follow
// each other, but appear at once. Only the product and short video templates close on a card.
func Apply(tl *domain.EditTimeline, template domain.ProductionTemplate, animate bool, skip func(i int) bool) []string {
	last := len(tl.Clips) - 1
	if template != domain.TemplateProductCM && template != domain.TemplateSNSShort || last < 0 {
		return nil
	}
	var cards []int
	for i, c := range tl.Clips {
		if c.EndCard {
			cards = append(cards, i)
		}
	}
	if len(cards) == 0 && !tl.Clips[last].Manual.EndCard {
		cards = []int{last}
	}
	var notes []string
	for _, i := range cards {
		if skip(i) {
			continue
		}
		c := &tl.Clips[i]
		c.EndCard = true
		if !c.Manual.Texts {
			c.Texts = Arrange(c.Texts, c.Length(), animate)
		}
		notes = append(notes, fmt.Sprintf("クリップ %d をエンドカードにした（商品名・PR は上、価格 → CTA の順に下）", i+1))
	}
	return notes
}

// TextCounts is how many texts each clip has, for Added.
func TextCounts(clips []domain.EditClip) []int {
	out := make([]int, len(clips))
	for i, c := range clips {
		out[i] = len(c.Texts)
	}
	return out
}

// Added dresses the texts laid on tl since had was counted (TextCounts): they enter as the preset of tl says and, on an
// end card, sit and follow each other as the card places them. The texts that were there are not touched.
func Added(tl domain.EditTimeline, had []int) {
	preset, ok := stylepreset.Named(stylepreset.Setting(tl.Style.Preset))
	for i := range tl.Clips {
		c := &tl.Clips[i]
		added := c.Texts[had[i]:]
		if len(added) == 0 {
			continue
		}
		if ok {
			for j := range added {
				added[j].Animation = preset.TextAnimation(added[j].Role)
			}
		}
		if !c.EndCard {
			continue
		}
		pending := slices.Clone(added)
		n := 0
		for _, e := range Arrange(c.Texts, c.Length(), animates(tl.Style)) {
			if k := slices.IndexFunc(pending, func(p textel.Element) bool { return p.Role == e.Role && p.Text == e.Text }); k >= 0 {
				added[n], n = e, n+1
				pending = slices.Delete(pending, k, k+1)
			}
		}
	}
}

// Refit lays out again the end cards of tl that are no longer as long as in was, the clips tl was made from (in the
// same order), so that the price still appears before the call to action. Texts set by hand are not moved.
func Refit(tl domain.EditTimeline, was []domain.EditClip) {
	for i := range tl.Clips {
		if c := &tl.Clips[i]; c.EndCard && !c.Manual.Texts && c.Length() != was[i].Length() {
			c.Texts = Arrange(c.Texts, c.Length(), animates(tl.Style))
		}
	}
}

// animates reports whether the texts of an end card enter with an animation: not under a preset without one.
func animates(style editfx.TimelineStyle) bool {
	preset, ok := stylepreset.Named(stylepreset.Setting(style.Preset))
	return !ok || preset.Animation != ""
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
