// Package framerepo rewrites the References of a Shot when the user replaces or removes one of its frames (Issue #1303). It is a package of its own because repository is at its
// size limit.
package framerepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Repository writes the frames of Shots.
type Repository struct{ db *repository.DB }

// New returns a Repository backed by db.
func New(db *repository.DB) *Repository { return &Repository{db: db} }

// Update replaces the References of the Shot with what change makes of them, in one transaction. A Shot that does not exist is repository.ErrNotFound; one that is being
// generated, repaired or judged is repository.ErrShotBusy (the generation reads the frames).
func (r *Repository) Update(ctx context.Context, shotID string, change func([]domain.Reference) []domain.Reference) error {
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		var raw, state string
		err := tx.QueryRowContext(ctx, `SELECT shot_spec, state FROM shot WHERE id = ?`, shotID).Scan(&raw, &state)
		if errors.Is(err, sql.ErrNoRows) {
			return repository.ErrNotFound
		}
		if err != nil {
			return err
		}
		if !domain.ShotState(state).CanPinReference() {
			return repository.ErrShotBusy
		}
		next, err := domain.WithReferences([]byte(raw), change(domain.Shot{ShotSpec: []byte(raw)}.References()))
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE shot SET shot_spec = ? WHERE id = ?`, string(next), shotID)
		return err
	})
	if err != nil {
		return fmt.Errorf("update frames: %w", err)
	}
	return nil
}
