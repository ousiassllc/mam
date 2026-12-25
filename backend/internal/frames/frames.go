// Package frames is the start and end frame of a Shot (Issue #1303; spec/spec.md §11 "First Frame / Last Frame"): the two still images of its Reference Pack a clip starts from and
// ends on. The start frame is the Keyframe; the end frame is made only for the Shots that need one.
package frames

import (
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// Frame says which end of the clip an image fixes.
type Frame string

// The frames of a Shot.
const (
	Start Frame = "start"
	End   Frame = "end"
)

// Valid reports whether f is a known frame.
func (f Frame) Valid() bool { return f == Start || f == End }

// Kind is the Reference kind that holds the frame.
func (f Frame) Kind() domain.ReferenceKind {
	if f == End {
		return domain.RefEndFrame
	}
	return domain.RefKeyframe
}

// Label is the frame as the user sees it.
func (f Frame) Label() string {
	if f == End {
		return "終了フレーム"
	}
	return "開始フレーム"
}

// Of is the frame a reference of the kind holds; false for any other reference.
func Of(k domain.ReferenceKind) (Frame, bool) {
	switch k {
	case domain.RefKeyframe:
		return Start, true
	case domain.RefEndFrame:
		return End, true
	}
	return "", false
}

// Find is the image of the frame in refs.
func Find(refs []domain.Reference, f Frame) (domain.Reference, bool) {
	i := slices.IndexFunc(refs, func(r domain.Reference) bool { return r.Kind == f.Kind() })
	if i < 0 {
		return domain.Reference{}, false
	}
	return refs[i], true
}

// Without is a copy of refs without the frame.
func Without(refs []domain.Reference, f Frame) []domain.Reference {
	return slices.DeleteFunc(slices.Clone(refs), func(r domain.Reference) bool { return r.Kind == f.Kind() })
}

// Put is a copy of refs in which ref, the image of a frame, takes the place of the image the frame had.
func Put(refs []domain.Reference, f Frame, ref domain.Reference) []domain.Reference {
	ref.Kind = f.Kind()
	return append(Without(refs, f), ref)
}
