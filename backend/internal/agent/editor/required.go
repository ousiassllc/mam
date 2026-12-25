package editor

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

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

// isRequired reports whether the telop is one of the required texts as it stands.
func isRequired(telop string, required []textel.Required) bool {
	return slices.ContainsFunc(required, func(r textel.Required) bool { return textel.Covers(r, telop) })
}

// asksFor reports whether one of the telops of the Shot is the required text r.
func asksFor(f ShotFacts, r textel.Required) bool {
	return slices.ContainsFunc(strings.Split(telopOf(f), "\n"), func(line string) bool { return textel.Covers(r, line) })
}

// captionTelops are the telops of the Shot that no required text shows, as one caption.
func captionTelops(f ShotFacts, required []textel.Required) string {
	var rest []string
	for line := range strings.SplitSeq(telopOf(f), "\n") {
		if line = strings.TrimSpace(line); line != "" && !isRequired(line, required) {
			rest = append(rest, line)
		}
	}
	return strings.Join(rest, " ")
}

// element is the text element the Editor Agent lays over a clip for r. The PR mark goes to the top left, clear of a
// logo in the middle. The product package sits in the lower middle of the picture, where the bottom band of the safe
// area of a tall video is: the price, the call to action, the product name and the texts of a clip that shows the
// product go to the top instead.
func element(r textel.Required, hasProduct bool) textel.Element {
	e := textel.Element{Role: r.Role, Text: r.Text}
	switch {
	case r.Role == textel.RolePR:
		e.Align = textel.AlignLeft
	case r.Role != textel.RoleBody || hasProduct:
		e.Position = textel.PositionTop
	}
	return e
}

// placeRequired lays the required texts of the Brief over the Rough Cut: the PR mark on every clip, any other text on the
// clip whose storyboard frame asks for it, else on the closing clip (the end card). Where in the safe area each goes
// follows from its role (textel.Normalize). A clip the user fixed is not touched; Final QC reports what is then missing.
// It changes the clips of tl in place and returns a note for each text placed.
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
		if slices.ContainsFunc(tl.Clips, func(c domain.EditClip) bool { return textel.Shown(r, c.Caption, c.Texts) }) {
			continue
		}
		at := open[len(open)-1]
		if i := slices.IndexFunc(open, func(i int) bool {
			f := shots[tl.Clips[i].ShotID]
			return slices.Contains(f.Texts, r) || asksFor(f, r)
		}); i >= 0 {
			at = open[i]
		}
		if add(at, r) {
			notes = append(notes, fmt.Sprintf("クリップ %d に%s「%s」を表示", at+1, r.Label(), strings.TrimSpace(r.Text)))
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
