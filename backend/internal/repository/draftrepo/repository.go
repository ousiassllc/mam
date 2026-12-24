// Package draftrepo persists draft generation (Issue #1305): whether a Project makes drafts, and what its Takes record about their stage.
// The setting is read with the Quality/Cost Policy (repository.PolicyRepository).
package draftrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// historySamples is how many of the latest Takes of a model are looked through for its time.
const historySamples = 50

// Repository reads and writes through DB.
type Repository struct{ db *repository.DB }

// New returns a Repository backed by db.
func New(db *repository.DB) *Repository { return &Repository{db: db} }

// SetEnabled turns draft generation of the Project on or off, or returns repository.ErrNotFound.
func (r *Repository) SetEnabled(ctx context.Context, projectID string, on bool) error {
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE project SET draft_generation = ? WHERE id = ?`, on, projectID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return repository.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set draft generation: %w", err)
	}
	return nil
}

// Record is what a Take stores about how it was made, besides what domain.TakeInfo has.
type Record struct {
	domain.TakeLineage
	draft.Mark
	AspectRatio string `json:"aspect_ratio"`
	Kind        string `json:"kind"` // domain.PartialTakeKind for a composed Take
}

// ShotRecords are the Records of the Takes of the Shot by Take ID.
func (r *Repository) ShotRecords(ctx context.Context, shotID string) (map[string]Record, error) {
	rows, err := r.db.Reader().QueryContext(ctx,
		`SELECT t.id, t.model_parameters FROM take t JOIN prompt_version pv ON pv.id = t.prompt_version_id WHERE pv.shot_id = ?`, shotID)
	if err != nil {
		return nil, fmt.Errorf("list take records: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]Record{}
	for rows.Next() {
		var id, params string
		if err := rows.Scan(&id, &params); err != nil {
			return nil, fmt.Errorf("list take records: %w", err)
		}
		var rec Record
		_ = json.Unmarshal([]byte(params), &rec) // parameters of another shape (a Take from before the record) have no stage
		out[id] = rec
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list take records: %w", err)
	}
	return out, nil
}

// Spec is the Shot Spec snapshot of the prompt version, or repository.ErrNotFound.
func (r *Repository) Spec(ctx context.Context, promptVersionID string) (json.RawMessage, error) {
	var snapshot string
	err := r.db.Reader().QueryRowContext(ctx, `SELECT shot_spec_snapshot FROM prompt_version WHERE id = ?`, promptVersionID).Scan(&snapshot)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, repository.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get prompt version: %w", err)
	}
	return json.RawMessage(snapshot), nil
}

// Seconds are how long the latest Takes of the model at the resolution took to make: the upscaled ones for MethodUpscale, else the generated
// ones (a regeneration is a generation).
func (r *Repository) Seconds(ctx context.Context, model domain.ModelName, resolution string, method draft.Method) ([]float64, error) {
	rows, err := r.db.Reader().QueryContext(ctx,
		`SELECT json_extract(model_parameters, '$.generation_seconds') FROM take
		 WHERE model_name = ? AND json_valid(model_parameters) AND json_extract(model_parameters, '$.resolution') = ?
		   AND (COALESCE(json_extract(model_parameters, '$.promote_method'), '') = 'upscale') = ? AND json_extract(model_parameters, '$.generation_seconds') > 0
		 ORDER BY created_at DESC LIMIT ?`, model, resolution, method == draft.MethodUpscale, historySamples)
	if err != nil {
		return nil, fmt.Errorf("list take times: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []float64
	for rows.Next() {
		var s float64
		if err := rows.Scan(&s); err != nil {
			return nil, fmt.Errorf("list take times: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list take times: %w", err)
	}
	return out, nil
}
