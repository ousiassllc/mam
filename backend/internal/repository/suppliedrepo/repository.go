// Package suppliedrepo persists how a Project treats its supplied photos, and registers the supplied photo of a product in the
// World State and the Reference Library (spec/spec.md §10.2).
package suppliedrepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Repository reads and writes through DB; a write of the World State appends a new version of it.
type Repository struct {
	db     *repository.DB
	worlds *repository.WorldRepository
}

// New returns a Repository backed by db.
func New(db *repository.DB) *Repository {
	return &Repository{db: db, worlds: repository.NewWorldRepository(db)}
}

// Mode is the supplied photo mode of the Project, or repository.ErrNotFound.
func (r *Repository) Mode(ctx context.Context, projectID string) (supplied.Mode, error) {
	var m supplied.Mode
	err := r.db.Reader().QueryRowContext(ctx, `SELECT supplied_photo_mode FROM project WHERE id = ?`, projectID).Scan(&m)
	if errors.Is(err, sql.ErrNoRows) {
		return "", repository.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("get supplied photo mode: %w", err)
	}
	return m, nil
}

// SetMode changes the supplied photo mode of the Project, or returns repository.ErrNotFound.
func (r *Repository) SetMode(ctx context.Context, projectID string, m supplied.Mode) error {
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE project SET supplied_photo_mode = ? WHERE id = ?`, m, projectID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return repository.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("set supplied photo mode: %w", err)
	}
	return nil
}

// RegisterProduct puts the supplied photo of the Product Reference into the slot of its sheet (geometry for the shape, label for
// the detail) of the Product of its name (which joins the World State of the trunk or the Branch when it is not there yet) and
// into the Reference Library. A slot that holds an image or is LOCKed is left alone.
func (r *Repository) RegisterProduct(ctx context.Context, projectID, branchID string, ref domain.Reference) error {
	name := strings.TrimSpace(ref.Name)
	if name == "" {
		return nil
	}
	world, err := r.worlds.World(ctx, projectID, branchID)
	if err != nil {
		return err
	}
	p, ok := world.Product(name)
	held, lockName, update := p.GeometryReferenceAssetID, domain.LockParamGeometry,
		`UPDATE product SET geometry_reference_asset_id = ? WHERE id = ? AND geometry_reference_asset_id IS NULL`
	if ref.Sheet == domain.SheetDetail {
		held, lockName, update = p.LabelReferenceAssetID, domain.LockParamLabel,
			`UPDATE product SET label_reference_asset_id = ? WHERE id = ? AND label_reference_asset_id IS NULL`
	}
	if ok && held != "" {
		return nil
	}
	err = r.worlds.EditWorld(ctx, projectID, branchID, func(ctx context.Context, tx *sql.Tx) error {
		id, err := productID(ctx, tx, projectID, branchID, name)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			update+` AND NOT EXISTS (SELECT 1 FROM lock WHERE target_type = 'product' AND target_id = ? AND parameter_name = ? AND mode = 'lock')`,
			ref.AssetID, id, id, lockName); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx,
			`INSERT INTO reference_item (id, project_id, asset_id, kind, name, tags, source, source_shot_id, created_at)
			 SELECT ?, ?, ?, ?, ?, '[]', ?, NULL, ? WHERE NOT EXISTS (SELECT 1 FROM reference_item WHERE project_id = ? AND asset_id = ?)`,
			domain.NewID(), projectID, ref.AssetID, domain.RefProduct, ref.LibraryName(), domain.SourceUploaded,
			repository.FormatTime(time.Now()), projectID, ref.AssetID)
		return err
	})
	if err != nil {
		return fmt.Errorf("register supplied product photo: %w", err)
	}
	return nil
}

// productID is the ID of the Product named name, added when the trunk (or Branch) has none.
func productID(ctx context.Context, tx *sql.Tx, projectID, branchID, name string) (string, error) {
	branch := sql.NullString{String: branchID, Valid: branchID != ""}
	rows, err := tx.QueryContext(ctx, `SELECT id, name FROM product WHERE project_id = ? AND branch_id IS ?`, projectID, branch)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()
	var ids, names []string
	for rows.Next() {
		var id, n string
		if err := rows.Scan(&id, &n); err != nil {
			return "", err
		}
		ids, names = append(ids, id), append(names, n)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if i := slices.IndexFunc(names, func(n string) bool { return domain.SameReferenceName(n, name) }); i >= 0 {
		return ids[i], nil
	}
	id := domain.NewID()
	_, err = tx.ExecContext(ctx, `INSERT INTO product (id, project_id, branch_id, name) VALUES (?, ?, ?, ?)`, id, projectID, branch, name)
	return id, err
}
