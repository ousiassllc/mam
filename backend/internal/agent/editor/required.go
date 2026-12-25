package editor

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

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
		c.Texts = append(slices.Clip(c.Texts), textel.Element{Role: r.Role, Text: r.Text, Animation: defaultAnimation(r.Role)})
		return true
	}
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
		if i := slices.IndexFunc(open, func(i int) bool { return slices.Contains(shots[tl.Clips[i].ShotID].Texts, r) }); i >= 0 {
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
				clips[i].Texts = append(slices.Clip(clips[i].Texts), textel.Element{Role: r.Role, Text: r.Text})
			}
		}
	}
}
