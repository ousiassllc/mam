// Package stylerepo stores the Style Preset setting of a Project.
package stylerepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/stylepreset"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Repository reads and writes project.style_preset.
type Repository struct{ db *repository.DB }

// New returns a Repository backed by db.
func New(db *repository.DB) *Repository { return &Repository{db: db} }

// Setting is the stored setting of a Project with what Auto is resolved from.
type Setting struct {
	Preset   stylepreset.Setting
	Template domain.ProductionTemplate
	Mood     string
}

// Get returns the setting of the Project or repository.ErrNotFound.
func (r *Repository) Get(ctx context.Context, projectID string) (Setting, error) {
	var s Setting
	err := r.db.Reader().QueryRowContext(ctx,
		`SELECT p.style_preset, p.production_template, COALESCE(json_extract(b.content, '$.mood'), '')
		 FROM project p LEFT JOIN brief b ON b.project_id = p.id WHERE p.id = ?`, projectID).Scan(&s.Preset, &s.Template, &s.Mood)
	if errors.Is(err, sql.ErrNoRows) {
		return Setting{}, repository.ErrNotFound
	}
	if err != nil {
		return Setting{}, fmt.Errorf("get style preset: %w", err)
	}
	return s, nil
}

// Set stores the setting of the Project; repository.ErrNotFound when there is no such Project.
func (r *Repository) Set(ctx context.Context, projectID string, preset stylepreset.Setting) error {
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE project SET style_preset = ? WHERE id = ?`, preset, projectID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return repository.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set style preset: %w", err)
	}
	return nil
}
