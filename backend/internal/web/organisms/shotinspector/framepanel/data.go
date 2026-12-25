// Package framepanel draws the start and end frame of a Shot and the ways to check, remake and replace them (Issue #1303): in the Shot Inspector (both frames) and under a frame's
// card in the chat (that frame (and under the start frame's, the end frame)).
package framepanel

import (
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/web/paths"
)

// Data is the frames of one Shot.
type Data struct {
	ShotID     string
	ProjectID  string
	References []domain.Reference
	// Library is the Reference Library images a frame can be replaced with.
	Library []domain.ReferenceItem
	// Busy is true while the Shot is being generated, repaired or judged: the frames are not changed meanwhile.
	Busy bool
	// Card is the frame of the chat card the panel is under; "" in the Shot Inspector.
	Card frames.Frame
}

// url is the URL of the frames of the Shot (frame "" for the panel), keeping the card the panel is under.
func (d Data) url(frame frames.Frame) string {
	u := paths.Shot(d.ShotID, "frames")
	if frame != "" {
		u = paths.Shot(d.ShotID, "frames", string(frame))
	}
	if d.Card != "" {
		u += "?card=" + string(d.Card)
	}
	return u
}

// shown is the frames the panel offers: both, but only the end frame under the card of an end frame (the card of a start frame is where the end frame is added).
func (d Data) shown() []frames.Frame {
	if d.Card == frames.End {
		return []frames.Frame{frames.End}
	}
	return []frames.Frame{frames.Start, frames.End}
}

func (d Data) find(f frames.Frame) *domain.Reference {
	if r, ok := frames.Find(d.References, f); ok {
		return &r
	}
	return nil
}

func (d Data) hasStart() bool { return d.find(frames.Start) != nil }

// selectID is unique on a page that draws the panels of several cards.
func (d Data) selectID(f frames.Frame) string {
	return "frame-library-" + d.ShotID + "-" + string(d.Card) + "-" + string(f)
}

func makeLabel(f frames.Frame, exists bool) string {
	if exists {
		return f.Label() + "を作り直す"
	}
	return f.Label() + "を作る"
}
