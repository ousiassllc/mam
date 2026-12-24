package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// GenerationRepository persists what generation produces: the Canonical Shot Spec of a Shot,
// its prompt versions, Reference Pack, Takes and their cost (spec/architecture/er.md §4).
// All writes go through DB.Write.
type GenerationRepository struct {
	db  *DB
	now func() time.Time
}

// NewGenerationRepository returns a GenerationRepository backed by db.
func NewGenerationRepository(db *DB) *GenerationRepository {
	return &GenerationRepository{db: db, now: time.Now}
}

// SavePromptedSpec stores the Canonical Shot Spec in shot.shot_spec (keeping the other keys)
// and appends a prompt_version whose snapshot is the resulting shot_spec. adapterOutput is
// stored in prompt_version.model_adapter_output; noteRefs (the note versions the Prompt Planner
// was given, nil for none) in prompt_version.note_refs.
func (r *GenerationRepository) SavePromptedSpec(ctx context.Context, shotID string, spec domain.ShotSpec, adapterOutput json.RawMessage, noteRefs []domain.NoteRef) (domain.PromptVersion, error) {
	return r.savePromptVersion(ctx, shotID, spec, adapterOutput, noteRefs, true)
}

// SaveCandidateSpec appends a prompt_version for a Prompt Candidate like SavePromptedSpec does, but
// leaves shot.shot_spec as it is: the Candidates of a Shot are alternatives, and only the one the
// Judge picks becomes the spec of the Shot (AdoptSpec).
func (r *GenerationRepository) SaveCandidateSpec(ctx context.Context, shotID string, spec domain.ShotSpec, adapterOutput json.RawMessage, noteRefs []domain.NoteRef) (domain.PromptVersion, error) {
	return r.savePromptVersion(ctx, shotID, spec, adapterOutput, noteRefs, false)
}

func (r *GenerationRepository) savePromptVersion(ctx context.Context, shotID string, spec domain.ShotSpec, adapterOutput json.RawMessage, noteRefs []domain.NoteRef, adopt bool) (domain.PromptVersion, error) {
	var pv domain.PromptVersion
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		current, _, err := readShotSpec(ctx, tx, shotID)
		if err != nil {
			return err
		}
		pv, err = r.writeSpec(ctx, tx, shotID, current, spec, adapterOutput, noteRefs, adopt)
		return err
	})
	if err != nil {
		return domain.PromptVersion{}, fmt.Errorf("save prompted spec: %w", err)
	}
	return pv, nil
}

// AdoptSpec merges the Canonical Shot Spec of a Prompt Candidate into shot.shot_spec (keeping the
// other keys), so that the Shot carries the spec of the Take the Judge picked.
func (r *GenerationRepository) AdoptSpec(ctx context.Context, shotID string, spec domain.ShotSpec) error {
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		var current string
		if err := tx.QueryRowContext(ctx, `SELECT shot_spec FROM shot WHERE id = ?`, shotID).Scan(&current); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		merged, err := domain.MergeShotSpec(json.RawMessage(current), spec)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE shot SET shot_spec = ? WHERE id = ?`, string(merged), shotID)
		return err
	})
	if err != nil {
		return fmt.Errorf("adopt spec: %w", err)
	}
	return nil
}

// SaveEditedSpec stores a Canonical Shot Spec the user edited by hand (F-06, DIRECTOR MODE) as a
// new prompt_version. LOCK is judged on the data being written: it returns ErrLocked (wrapping the
// names of the LOCKed parameters the edit touches) and writes nothing when a LOCKed part or, with
// Prompt LOCKed, any part of the current spec would change; ErrConflict while the Shot is being
// generated or repaired (the Repair saves its own spec at its end and would overwrite the edit);
// ErrNotFound for an unknown Shot. A Shot without a spec has nothing to be LOCKed.
func (r *GenerationRepository) SaveEditedSpec(ctx context.Context, shotID string, spec domain.ShotSpec) (domain.PromptVersion, error) {
	var pv domain.PromptVersion
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		current, state, err := readShotSpec(ctx, tx, shotID)
		if err != nil {
			return err
		}
		if !state.CanEditSpec() {
			return ErrConflict
		}
		if old, ok := (domain.Shot{ShotSpec: json.RawMessage(current)}).CanonicalSpec(); ok {
			locks, err := readParameterLocks(ctx, tx, `target_type = ? AND target_id = ?`, domain.LockTargetShot, shotID)
			if err != nil {
				return err
			}
			if hit := domain.LockedChanges(locks, old, spec); len(hit) > 0 {
				return &LockedParametersError{Parameters: hit}
			}
		}
		pv, err = r.writeSpec(ctx, tx, shotID, current, spec, nil, nil, true)
		return err
	})
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrConflict) || errors.Is(err, ErrLocked) {
		return domain.PromptVersion{}, err
	}
	if err != nil {
		return domain.PromptVersion{}, fmt.Errorf("save edited spec: %w", err)
	}
	return pv, nil
}

// readShotSpec reads shot.shot_spec and the state of the Shot.
func readShotSpec(ctx context.Context, tx *sql.Tx, shotID string) (string, domain.ShotState, error) {
	var (
		spec  string
		state domain.ShotState
	)
	if err := tx.QueryRowContext(ctx, `SELECT shot_spec, state FROM shot WHERE id = ?`, shotID).Scan(&spec, &state); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	return spec, state, nil
}

// writeSpec appends a prompt_version whose snapshot is the spec merged into the shot_spec JSON
// current, recording the note versions the spec was planned with. adopt also stores the merged spec
// in shot.shot_spec.
func (r *GenerationRepository) writeSpec(ctx context.Context, tx *sql.Tx, shotID, current string, spec domain.ShotSpec, adapterOutput json.RawMessage, noteRefs []domain.NoteRef, adopt bool) (domain.PromptVersion, error) {
	merged, err := domain.MergeShotSpec(json.RawMessage(current), spec)
	if err != nil {
		return domain.PromptVersion{}, err
	}
	if adopt {
		if _, err := tx.ExecContext(ctx, `UPDATE shot SET shot_spec = ? WHERE id = ?`, string(merged), shotID); err != nil {
			return domain.PromptVersion{}, err
		}
	}
	if noteRefs == nil {
		noteRefs = []domain.NoteRef{}
	}
	refs, err := json.Marshal(noteRefs)
	if err != nil {
		return domain.PromptVersion{}, err
	}
	var next int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_number), 0) + 1 FROM prompt_version WHERE shot_id = ?`, shotID).Scan(&next); err != nil {
		return domain.PromptVersion{}, err
	}
	pv := domain.PromptVersion{ID: domain.NewID(), ShotID: shotID, VersionNumber: next, SpecSnapshot: merged, AdapterOutput: adapterOutput, NoteRefs: noteRefs}
	var output any
	if len(adapterOutput) > 0 {
		output = string(adapterOutput)
	}
	_, err = tx.ExecContext(ctx,
		`INSERT INTO prompt_version (id, shot_id, version_number, shot_spec_snapshot, model_adapter_output, note_refs, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		pv.ID, shotID, next, string(merged), output, string(refs), FormatTime(r.now()))
	return pv, err
}

// NewReferencePack is the Reference Pack of a Shot with the image assets. Their cost is on the
// ledger already (AddCost, written when each image was paid for). References
// may include images that already exist (pinned from the Reference Library, or the images a World
// State reference slot holds): only the images in Assets are new.
type NewReferencePack struct {
	ProjectID  string
	ShotID     string
	References []domain.Reference
	Assets     []domain.Asset // the new image assets (type reference)
}

// SaveReferencePack replaces the Reference Pack of the Shot: the assets are inserted,
// the new images join the Project's Reference Library (spec/spec.md §10.1; the Keyframe stays
// with its Shot), the Characters and Products it names join the World State (when not already
// there) and the "references" key of shot.shot_spec is rewritten, in one transaction.
func (r *GenerationRepository) SaveReferencePack(ctx context.Context, p NewReferencePack) error {
	now := FormatTime(r.now())
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		var current, branchID string
		if err := tx.QueryRowContext(ctx,
			`SELECT sh.shot_spec, COALESCE(s.branch_id, '') FROM shot sh JOIN scene s ON s.id = sh.scene_id WHERE sh.id = ?`, p.ShotID).Scan(&current, &branchID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		for _, a := range p.Assets {
			if err := insertAsset(ctx, tx, a, now); err != nil {
				return err
			}
		}
		added := make(map[string]bool, len(p.Assets))
		for _, a := range p.Assets {
			added[a.ID] = true
		}
		for _, ref := range p.References {
			if !added[ref.AssetID] || !domain.ValidLibraryKind(ref.Kind) {
				continue
			}
			item := domain.ReferenceItem{
				ID: domain.NewID(), ProjectID: p.ProjectID, AssetID: ref.AssetID, Kind: ref.Kind,
				Name: libraryName(ref), Tags: []string{}, Source: domain.SourceGenerated, SourceShotID: p.ShotID,
			}
			if err := insertReferenceItem(ctx, tx, item, now); err != nil {
				return err
			}
		}
		// Only an image generated for this Pack, under a name the Art Director gave, adds an entity: a
		// pinned library item or a reused reference keeps the name it was saved with (a library item is
		// named after its image, "Mio（全身）", not after a Character), and was ensured when it was made.
		for _, ref := range p.References {
			if !added[ref.AssetID] {
				continue
			}
			if err := ensureWorldEntity(ctx, tx, p.ProjectID, branchID, ref); err != nil {
				return err
			}
		}
		next, err := domain.WithReferences(json.RawMessage(current), p.References)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE shot SET shot_spec = ? WHERE id = ?`, string(next), p.ShotID)
		return err
	})
	if err != nil {
		return fmt.Errorf("save reference pack: %w", err)
	}
	return nil
}

// libraryName is the name a generated reference gets in the Reference Library: the name the Art
// Director gave it, or its kind for a Style / Lighting image; at most domain.MaxReferenceNameRunes.
func libraryName(ref domain.Reference) string {
	name := strings.TrimSpace(ref.Name)
	if name == "" {
		name = ref.Kind.Label()
	}
	if r := []rune(name); len(r) > domain.MaxReferenceNameRunes {
		name = string(r[:domain.MaxReferenceNameRunes])
	}
	return name
}

// WorldContext returns the World State of the trunk of the Project, or of its Branch when branchID
// is set: its Characters, Products and Locations and the Camera and Story of the latest Shot.
func (r *GenerationRepository) WorldContext(ctx context.Context, projectID, branchID string) (domain.WorldContext, error) {
	return readWorld(ctx, r.db.Reader(), projectID, branchID)
}

// ShotLocks returns the AUTO / MANUAL / LOCK setting of the parameters of the Shot.
func (r *GenerationRepository) ShotLocks(ctx context.Context, shotID string) (domain.ParameterLocks, error) {
	return readParameterLocks(ctx, r.db.Reader(), `target_type = ? AND target_id = ?`, domain.LockTargetShot, shotID)
}
