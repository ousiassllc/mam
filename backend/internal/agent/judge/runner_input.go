package judge

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/judge/lockdims"
	"github.com/ousiassllc/mam/backend/internal/agent/judge/suppliedphotos"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// input gathers what the Judge needs: the spec the Take was generated from (with its Reference
// Pack), the neighbouring Shots, the LOCKed parameters and the face references of the Character.
func (r *Runner) input(ctx context.Context, ref repository.TakeRef) (Input, error) {
	snapshot := domain.Shot{ShotSpec: ref.SpecSnapshot}
	spec, ok := snapshot.CanonicalSpec()
	if !ok {
		return Input{}, fmt.Errorf("take %s: its prompt version has no Canonical Shot Spec", ref.Take.ID)
	}
	path, err := r.videoPath(ref.Take)
	if err != nil {
		return Input{}, err
	}
	in := Input{VideoPath: path, Spec: spec}
	if r.Sound != nil {
		in.Sound = r.Sound(ctx, ref.ProjectID, ref.SpecSnapshot, path)
	}
	if r.Policies != nil {
		policy, err := r.Policies.Get(ctx, ref.ProjectID)
		if err != nil {
			return Input{}, err
		}
		in.Template = policy.Template
	}
	if r.Brands != nil {
		brand, err := r.Brands.List(ctx, ref.ProjectID)
		if err != nil {
			return Input{}, err
		}
		in.Brand = brand
	}

	shots, err := r.Generations.StoryShots(ctx, ref.ProjectID, ref.BranchID)
	if err != nil {
		return Input{}, err
	}
	in.Previous, in.Next = neighbours(shots, ref.Take.ShotID)

	references := snapshot.References()
	for _, rf := range references {
		if img, ok := r.image(ctx, ref.ProjectID, rf.AssetID); ok {
			in.References = append(in.References, RefImage{Kind: rf.Kind, Name: rf.Name, MimeType: img.mime, Data: img.data})
		}
	}

	locks, err := r.Judges.Locks(ctx, ref.ProjectID)
	if err != nil {
		return Input{}, err
	}
	world, err := r.Generations.WorldContext(ctx, ref.ProjectID, ref.BranchID)
	if err != nil {
		return Input{}, err
	}
	shotLocks, err := r.Generations.ShotLocks(ctx, ref.Take.ShotID)
	if err != nil {
		return Input{}, err
	}
	in.Locked = lockdims.Of(spec, world, locks, shotLocks)

	if r.Projects != nil {
		brief, err := r.Projects.GetBrief(ctx, ref.ProjectID)
		if err != nil && !errors.Is(err, repository.ErrNotFound) {
			return Input{}, err
		}
		in.Supplied = suppliedphotos.Load(brief.Assets, func(id string) (string, []byte, bool) {
			img, ok := r.image(ctx, ref.ProjectID, id)
			return img.mime, img.data, ok
		})
	}

	if spec.Character != nil {
		if subject, ok := r.faceSubject(ctx, ref.ProjectID, *spec.Character, world, references); ok {
			in.FaceSubjects = []FaceSubject{subject}
		}
	}
	return in, nil
}

// neighbours returns the specs of the Shots before and after shotID in story order.
func neighbours(shots []repository.ShotRef, shotID string) (prev, next *domain.ShotSpec) {
	for i, s := range shots {
		if s.Shot.ID != shotID {
			continue
		}
		if i > 0 {
			if spec, ok := shots[i-1].Shot.CanonicalSpec(); ok {
				prev = &spec
			}
		}
		if i+1 < len(shots) {
			if spec, ok := shots[i+1].Shot.CanonicalSpec(); ok {
				next = &spec
			}
		}
		return prev, next
	}
	return nil, nil
}

// faceSubject is the Character of the Shot with its reference faces: the face_reference of the
// Series canon the Character was copied from (so that the face is measured against the same
// baseline in every Episode, F-29), the Character's own face_reference asset and the Character
// images of the Reference Pack that carry its name. Images that are the same file count once: an
// Episode's copy of the canon face must not weigh twice in the calibration of the thresholds.
func (r *Runner) faceSubject(ctx context.Context, projectID string, actor domain.SpecActor, world domain.WorldContext, refs []domain.Reference) (FaceSubject, bool) {
	// The Shot Spec names the Character by ID or by name, whichever the Prompt Planner wrote.
	var character *domain.WorldCharacter
	for i, c := range world.Characters {
		if c.ID == actor.ID || strings.EqualFold(strings.TrimSpace(c.Name), strings.TrimSpace(actor.ID)) {
			character = &world.Characters[i]
			break
		}
	}
	subject := FaceSubject{ID: actor.ID}
	if character == nil {
		return subject, false
	}
	seen := map[string]bool{}
	add := func(img storedImage, ok bool) {
		if ok && !seen[img.path] {
			seen[img.path] = true
			subject.ReferenceImages = append(subject.ReferenceImages, img.data)
		}
	}
	if id := character.SeriesFaceReferenceAssetID; id != "" {
		add(r.canonImage(ctx, id))
	}
	if id := character.FaceReferenceAssetID; id != "" {
		add(r.image(ctx, projectID, id))
	}
	for _, rf := range refs {
		if rf.Kind == domain.RefCharacter && strings.EqualFold(strings.TrimSpace(rf.Name), strings.TrimSpace(character.Name)) {
			add(r.image(ctx, projectID, rf.AssetID))
		}
	}
	return subject, len(subject.ReferenceImages) > 0
}
