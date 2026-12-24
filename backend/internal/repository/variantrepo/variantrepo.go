// Package variantrepo persists the plan variants of a Project (Issue #1302) and makes the Project that generates one of them. It is a
// package of its own because package repository is at its size limit.
package variantrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Repository persists variant sets. All writes go through repository.DB.Write.
type Repository struct {
	db  *repository.DB
	now func() time.Time
}

// New returns a Repository backed by db.
func New(db *repository.DB) *Repository { return &Repository{db: db, now: time.Now} }

// CreateSet stores a new proposal of the Project; the patterns keep their order.
func (r *Repository) CreateSet(ctx context.Context, projectID string, patterns []Pattern) (Set, error) {
	set := Set{ID: domain.NewID(), ProjectID: projectID, CreatedAt: r.now().UTC()}
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO variant_set (id, project_id, created_at) VALUES (?, ?, ?)`,
			set.ID, projectID, repository.FormatTime(set.CreatedAt)); err != nil {
			return err
		}
		for i, p := range patterns {
			content, err := json.Marshal(p.Doc)
			if err != nil {
				return err
			}
			v := Variant{ID: domain.NewID(), SetID: set.ID, Position: i, Pattern: p}
			if _, err := tx.ExecContext(ctx, `INSERT INTO variant (id, set_id, position, angle, hook, intent, content) VALUES (?, ?, ?, ?, ?, ?, ?)`,
				v.ID, set.ID, i, p.Angle, p.Hook, p.Intent, string(content)); err != nil {
				return err
			}
			set.Variants = append(set.Variants, v)
		}
		return nil
	})
	if err != nil {
		return Set{}, fmt.Errorf("create variant set: %w", err)
	}
	return set, nil
}

const variantSelect = `SELECT v.id, v.set_id, v.position, v.angle, v.hook, v.intent, v.content, COALESCE(v.child_project_id, ''),
	v.confirmed_at, v.auto_export, v.export_error, s.project_id FROM variant v JOIN variant_set s ON s.id = v.set_id`

type scanner interface{ Scan(...any) error }

func scan(row scanner) (v Variant, source string, err error) {
	var (
		content   string
		confirmed sql.NullString
	)
	if err = row.Scan(&v.ID, &v.SetID, &v.Position, &v.Angle, &v.Hook, &v.Intent, &content, &v.ChildProjectID, &confirmed, &v.AutoExport, &v.ExportError, &source); err != nil {
		return v, "", err
	}
	if err = json.Unmarshal([]byte(content), &v.Doc); err != nil {
		return v, "", fmt.Errorf("decode variant content: %w", err)
	}
	if confirmed.Valid {
		t, err := repository.ParseTime(confirmed.String)
		if err != nil {
			return v, "", err
		}
		v.ConfirmedAt = &t
	}
	return v, source, nil
}

// LatestSet returns the newest proposal of the Project or repository.ErrNotFound.
func (r *Repository) LatestSet(ctx context.Context, projectID string) (Set, error) {
	set := Set{ProjectID: projectID}
	var created string
	err := r.db.Reader().QueryRowContext(ctx, `SELECT id, created_at FROM variant_set WHERE project_id = ? ORDER BY rowid DESC LIMIT 1`, projectID).Scan(&set.ID, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Set{}, repository.ErrNotFound
	}
	if err != nil {
		return Set{}, fmt.Errorf("latest variant set: %w", err)
	}
	if set.CreatedAt, err = repository.ParseTime(created); err != nil {
		return Set{}, err
	}
	if set.Variants, err = r.list(ctx, ` WHERE v.set_id = ? ORDER BY v.position`, set.ID); err != nil {
		return Set{}, err
	}
	return set, nil
}

// Waiting are the patterns of every set of the Project that were chosen for generation and are not confirmed yet, oldest set first: a
// later proposal does not end the ones of an earlier one.
func (r *Repository) Waiting(ctx context.Context, sourceID string) ([]Variant, error) {
	return r.list(ctx, ` WHERE s.project_id = ? AND v.child_project_id IS NOT NULL AND v.confirmed_at IS NULL ORDER BY s.rowid, v.position`, sourceID)
}

// list reads the variants of where, which is one of the constants of this package.
func (r *Repository) list(ctx context.Context, where string, arg string) ([]Variant, error) {
	rows, err := r.db.Reader().QueryContext(ctx, variantSelect+where, arg)
	if err != nil {
		return nil, fmt.Errorf("list variants: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Variant
	for rows.Next() {
		v, _, err := scan(rows)
		if err != nil {
			return nil, fmt.Errorf("list variants: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// ByChild returns the variant the Project generates, with its source Project; repository.ErrNotFound when the Project is no variant.
func (r *Repository) ByChild(ctx context.Context, childID string) (Variant, string, error) {
	v, source, err := scan(r.db.Reader().QueryRowContext(ctx, variantSelect+` WHERE v.child_project_id = ?`, childID))
	if errors.Is(err, sql.ErrNoRows) {
		return Variant{}, "", repository.ErrNotFound
	}
	return v, source, err
}

// HasSet reports whether patterns were proposed for the Project.
func (r *Repository) HasSet(ctx context.Context, projectID string) (bool, error) {
	var has bool
	err := r.db.Reader().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM variant_set WHERE project_id = ?)`, projectID).Scan(&has)
	return has, err
}

// SetAutoExport marks whether the pattern belongs to a submission set and forgets the last export failure, so it is tried again.
func (r *Repository) SetAutoExport(ctx context.Context, variantID string, on bool) error {
	return r.exec(ctx, `UPDATE variant SET auto_export = ?, export_error = '' WHERE id = ?`, on, variantID)
}

// SetExportError records why the automatic export failed; it is not tried again until SetAutoExport.
func (r *Repository) SetExportError(ctx context.Context, variantID, message string) error {
	return r.exec(ctx, `UPDATE variant SET export_error = ? WHERE id = ?`, message, variantID)
}

// Confirm lets the generation of the variant start and, when ceiling is not nil, makes it the Project budget ceiling of the child.
// A variant that was confirmed already is left as it is.
func (r *Repository) Confirm(ctx context.Context, variantID string, ceiling *float64) error {
	return r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE variant SET confirmed_at = ? WHERE id = ? AND confirmed_at IS NULL AND child_project_id IS NOT NULL`,
			repository.FormatTime(r.now()), variantID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 || ceiling == nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE project SET project_budget_ceiling = ? WHERE id = (SELECT child_project_id FROM variant WHERE id = ?)`, *ceiling, variantID)
		return err
	})
}

// Allocated is the part of the source Project's budget ceiling its confirmed variants hold: the ceiling each was given, and for a
// finished one (READY or EXPORTED) only what it spent.
func (r *Repository) Allocated(ctx context.Context, sourceID string) (float64, error) {
	var sum float64
	err := r.db.Reader().QueryRowContext(ctx, `SELECT COALESCE(SUM(CASE WHEN p.state IN ('READY', 'EXPORTED')
		THEN (SELECT COALESCE(SUM(COALESCE(actual_cost, estimated_cost)), 0) FROM cost_ledger_entry WHERE project_id = p.id)
		ELSE p.project_budget_ceiling END), 0) FROM variant v
		JOIN variant_set s ON s.id = v.set_id JOIN project p ON p.id = v.child_project_id
		WHERE s.project_id = ? AND v.confirmed_at IS NOT NULL`, sourceID).Scan(&sum)
	return sum, err
}

func (r *Repository) exec(ctx context.Context, query string, args ...any) error {
	return r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	})
}
