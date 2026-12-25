package editor

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// telopOf is the telops of the Shot, one a line: those of its storyboard frame, else its dialogue line when that is one.
func telopOf(f ShotFacts) string {
	if f.Telop != "" {
		return f.Telop
	}
	text, _ := textel.ParseTelop(f.Dialogue)
	return text
}

// asksFor reports whether one of the telops of the Shot writes the required text r in full.
func asksFor(f ShotFacts, r textel.Required) bool {
	return slices.ContainsFunc(strings.Split(telopOf(f), "\n"), func(line string) bool { return textel.Shown(r, line, nil) })
}

// captionTelops are the telop lines of the Shot that write something beyond the elements of its clip, as one caption. A
// line is kept whole or dropped: cutting a text out of a sentence would break it.
func captionTelops(f ShotFacts, elements []textel.Element) string {
	var rest []string
	for line := range strings.SplitSeq(telopOf(f), "\n") {
		if slices.ContainsFunc(elements, func(e textel.Element) bool { return textel.Covers(textel.Required{Text: e.Text}, line) }) {
			continue
		}
		left := line
		for _, e := range elements {
			left = textel.Without(left, e.Text)
		}
		// Punctuation left around the texts of the elements is no telop of its own.
		if strings.ContainsFunc(left, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			rest = append(rest, strings.TrimSpace(line))
		}
	}
	return strings.Join(rest, " ")
}

// element is the text element the Editor Agent lays over a clip for r. The PR mark goes to the top left, clear of a
// logo in the middle. The product package sits in the lower middle of the picture, where the bottom band of the safe
// area of a tall video is: the price, the call to action, the product name and the texts of a clip that shows the
// product go to the top instead.
func element(r textel.Required, hasProduct bool) textel.Element {
	e := textel.Element{Role: r.Role, Text: r.Text, Animation: defaultAnimation(r.Role)}
	switch {
	case r.Role == textel.RolePR:
		e.Align = textel.AlignLeft
	case r.Role != textel.RoleBody || hasProduct:
		e.Position = textel.PositionTop
	}
	return e
}

// placeRequired lays the required texts of the Brief over the Rough Cut: the PR mark on every clip, any other text on the
// clips whose telops write it and on the clip whose storyboard frame asks for it; a text that no telop writes and no
// clip shows yet goes to the latter, else to the closing clip (the end card). Where in the safe area each goes follows
// from its role (textel.Normalize). A clip the user fixed is not touched; Final QC reports what is then missing. It
// changes the clips of tl in place and returns a note for each text placed.
func placeRequired(tl domain.EditTimeline, required []textel.Required, shots map[string]ShotFacts) []string {
	var open []int
	for i, c := range tl.Clips {
		if !shots[c.ShotID].EditingFixed {
			open = append(open, i)
		}
	}
	if len(open) == 0 {
		return nil
	}
	var notes []string
	add := func(i int, r textel.Required) bool {
		c := &tl.Clips[i]
		if textel.Shown(r, c.Caption, c.Texts) || len(c.Texts) >= textel.MaxElements {
			return false
		}
		c.Texts = append(slices.Clip(c.Texts), element(r, shots[c.ShotID].HasProduct))
		return true
	}
	// The PR mark first: elements of one position are stacked in their order, and it takes the corner.
	required = slices.Clone(required)
	slices.SortStableFunc(required, func(a, b textel.Required) int {
		return cmp.Compare(btoi(b.Role == textel.RolePR), btoi(a.Role == textel.RolePR))
	})
	for _, r := range required {
		if r.Role == textel.RolePR {
			placed := false
			for _, i := range open {
				placed = add(i, r) || placed
			}
			if placed {
				notes = append(notes, fmt.Sprintf("%s「%s」をクリップ全体に表示", r.Label(), r.Text))
			}
			continue
		}
		var at []int
		for _, i := range open {
			if asksFor(shots[tl.Clips[i].ShotID], r) {
				at = append(at, i)
			}
		}
		if len(at) == 0 && slices.ContainsFunc(tl.Clips, func(c domain.EditClip) bool { return textel.Shown(r, c.Caption, c.Texts) }) {
			continue
		}
		if i := slices.IndexFunc(open, func(i int) bool { return slices.Contains(shots[tl.Clips[i].ShotID].Texts, r) }); i >= 0 && !slices.Contains(at, open[i]) {
			at = append(at, open[i])
		}
		if len(at) == 0 {
			at = append(at, open[len(open)-1])
		}
		for _, i := range at {
			if add(i, r) {
				notes = append(notes, fmt.Sprintf("クリップ %d に%s「%s」を表示", i+1, r.Label(), strings.TrimSpace(r.Text)))
			}
		}
	}
	return notes
}

// MarkInserted puts the PR mark on the clips an Editor → Reshoot round put into the cut (those of the Shots of reqs),
// so that the disclosure stays on every clip. It changes clips in place.
func MarkInserted(clips []domain.EditClip, reqs []domain.ReshootRequest, required []textel.Required) {
	for i, c := range clips {
		if !slices.ContainsFunc(reqs, func(r domain.ReshootRequest) bool { return r.ShotID == c.ShotID }) {
			continue
		}
		for _, r := range required {
			if r.Role == textel.RolePR && !textel.Shown(r, c.Caption, c.Texts) && len(c.Texts) < textel.MaxElements {
				clips[i].Texts = append(slices.Clip(clips[i].Texts), element(r, false))
			}
		}
	}
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
