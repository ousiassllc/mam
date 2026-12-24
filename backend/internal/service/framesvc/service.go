// Package framesvc replaces and removes the start and end frame of a Shot with images that exist already (Issue #1303): a Library image, or the start frame of the next Shot.
// Making a new frame is a generation job (generation.Orchestrator.StartFrame). The Shot screen, the chat cards and the MCP tools go through it. Like shotaudiosvc it does not
// import package service, which holds it and is at its line limit.
package framesvc

import (
	"context"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/framerepo"
)

// Source is where the new image of a frame comes from.
type Source string

// Sources of a frame.
const (
	SourceLibrary  Source = "library"   // an image of the Reference Library of the Project (ReferenceID)
	SourceNextShot Source = "next_shot" // the start frame of the next Shot (end frame only)
	SourceNone     Source = "none"      // no image: the end frame is removed
)

// Change replaces or removes one frame.
type Change struct {
	Frame       frames.Frame
	Source      Source
	ReferenceID string
}

// ErrNotFound is what Get returns for a Shot that does not exist.
var ErrNotFound = repository.ErrNotFound

// InvalidError is a change that cannot be made. Field names the input; Message is shown to the user.
type InvalidError struct{ Field, Message string }

func (e *InvalidError) Error() string { return "invalid input: " + e.Field + ": " + e.Message }

// Service changes the frames of Shots.
type Service struct {
	repo    *framerepo.Repository
	gens    *repository.GenerationRepository
	library *repository.ReferenceRepository
}

// New returns the Service.
func New(db *repository.DB, gens *repository.GenerationRepository, library *repository.ReferenceRepository) *Service {
	return &Service{repo: framerepo.New(db), gens: gens, library: library}
}

// View is what the panel of the frames of a Shot shows.
type View struct {
	ShotID, ProjectID string
	State             domain.ShotState
	References        []domain.Reference
	// Library are the images a frame can be replaced with.
	Library []domain.ReferenceItem
}

// Get is the frames of the Shot. A Shot that does not exist is ErrNotFound.
func (s *Service) Get(ctx context.Context, shotID string) (View, error) {
	ref, err := s.gens.GetShot(ctx, shotID)
	if err != nil {
		return View{}, err
	}
	library, err := s.library.List(ctx, ref.ProjectID, repository.ReferenceFilter{})
	if err != nil {
		return View{}, err
	}
	return View{ShotID: shotID, ProjectID: ref.ProjectID, State: ref.Shot.State, References: ref.Shot.References(), Library: library}, nil
}

// Set applies the change to the Shot. A missing Shot or Library image is repository.ErrNotFound, a busy Shot repository.ErrShotBusy, anything else that cannot be done an
// *InvalidError.
func (s *Service) Set(ctx context.Context, shotID string, c Change) error {
	if !c.Frame.Valid() {
		return &InvalidError{Field: "frame", Message: "frame は start か end を指定してください"}
	}
	ref, err := s.gens.GetShot(ctx, shotID)
	if err != nil {
		return err
	}
	refs := ref.Shot.References()
	if _, ok := frames.Find(refs, frames.Start); !ok && c.Frame == frames.End && c.Source != SourceNone {
		return &InvalidError{Field: "frame", Message: "開始フレーム（Keyframe）がありません。先に Reference Pack を作成してください"}
	}
	var next domain.Reference
	switch {
	case c.Source == SourceNone && c.Frame == frames.End:
		return s.repo.Update(ctx, shotID, func(refs []domain.Reference) []domain.Reference { return frames.Without(refs, c.Frame) })
	case c.Source == SourceLibrary:
		if c.ReferenceID == "" {
			return &InvalidError{Field: "reference_id", Message: "参照画像を選んでください"}
		}
		item, err := s.library.Get(ctx, ref.ProjectID, c.ReferenceID)
		if err != nil {
			return err
		}
		old, _ := frames.Find(refs, c.Frame) // the prompt says what the frame should show: a remake keeps it
		next = domain.Reference{AssetID: item.AssetID, LibraryItem: item.ID, Prompt: old.Prompt}
	case c.Source == SourceNextShot && c.Frame == frames.End:
		start, ok, err := s.nextStart(ctx, ref)
		if err != nil {
			return err
		}
		if !ok {
			return &InvalidError{Field: "source", Message: "次の Shot に開始フレーム（Keyframe）がありません"}
		}
		next = domain.Reference{AssetID: start.AssetID, Chosen: true, Prompt: start.Prompt, Model: start.Model, Use: start.Use}
	default:
		return &InvalidError{Field: "source", Message: "この指定ではフレームを変えられません"}
	}
	return s.repo.Update(ctx, shotID, func(refs []domain.Reference) []domain.Reference { return frames.Put(refs, c.Frame, next) })
}

// nextStart is the start frame of the Shot after ref in story order.
func (s *Service) nextStart(ctx context.Context, ref repository.ShotRef) (domain.Reference, bool, error) {
	shots, err := s.gens.StoryShots(ctx, ref.ProjectID, ref.Scene.BranchID)
	if err != nil {
		return domain.Reference{}, false, err
	}
	i := slices.IndexFunc(shots, func(r repository.ShotRef) bool { return r.Shot.ID == ref.Shot.ID })
	if i < 0 || i+1 >= len(shots) {
		return domain.Reference{}, false, nil
	}
	start, ok := frames.Find(shots[i+1].Shot.References(), frames.Start)
	return start, ok, nil
}

// OfImage is the Shot of the Project whose start or end frame the image is, and which of the two; ok is false for any other image. An image that is the start frame of one
// Shot and the end frame of the one before it (SourceNextShot) is the start frame.
func (s *Service) OfImage(ctx context.Context, projectID, assetID string) (shotID string, f frames.Frame, ok bool, err error) {
	shots, err := s.gens.StoryShots(ctx, projectID, "")
	if err != nil {
		return "", "", false, err
	}
	if ref, err := s.gens.ShotOfKeyframe(ctx, projectID, assetID); err == nil {
		shots = append(shots, ref) // a Shot of a Branch is not in the trunk story
	}
	for _, want := range []frames.Frame{frames.Start, frames.End} {
		for _, ref := range shots {
			if r, found := frames.Find(ref.Shot.References(), want); found && r.AssetID == assetID {
				return ref.Shot.ID, want, true, nil
			}
		}
	}
	return "", "", false, nil
}
