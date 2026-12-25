package variantrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// CreateChild makes the Project that generates the variant, or returns the one it has already. The Project is AUTO and starts at
// VISUAL_DESIGN with the variant's Concept / Script as its script version 1 (choosing the pattern is the approval of its script). It gets
// its own copy of the source Project's settings (draft generation, supplied photo mode and Judge features included), budget ceilings, Quality/Cost Policy overrides, cloned voices, Brief, assets, Reference Library, Characters, Products, Locations,
// World State and Project LOCKs and Brand constraints; the asset files are shared. notice is the first message of its thread.
func (r *Repository) CreateChild(ctx context.Context, variantID, notice string) (string, error) {
	var childID string
	now := repository.FormatTime(r.now())
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		v, source, err := scan(tx.QueryRowContext(ctx, variantSelect+` WHERE v.id = ?`, variantID))
		if errors.Is(err, sql.ErrNoRows) {
			return repository.ErrNotFound
		}
		if err != nil || v.ChildProjectID != "" {
			childID = v.ChildProjectID
			return err
		}
		childID = domain.NewID()
		c := copier{tx: tx, source: source, child: childID, now: now, ids: map[string]string{}}
		if err := c.project(ctx); err != nil {
			return err
		}
		content, err := json.Marshal(v.Doc)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO script_version (id, project_id, version_number, content, created_at) VALUES (?, ?, 1, ?, ?)`,
			domain.NewID(), childID, string(content), now); err != nil {
			return fmt.Errorf("insert script: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO chat_message (id, project_id, role, kind, content, created_at) VALUES (?, ?, 'assistant', 'text', ?, ?)`,
			domain.NewID(), childID, notice, now); err != nil {
			return fmt.Errorf("insert notice: %w", err)
		}
		_, err = tx.ExecContext(ctx, `UPDATE variant SET child_project_id = ? WHERE id = ?`, childID, variantID)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("create variant project: %w", err)
	}
	return childID, nil
}

// copier copies one Project's rows to another inside a transaction; ids maps an old asset or entity id to the new one.
type copier struct {
	tx            *sql.Tx
	source, child string
	now           string
	ids           map[string]string
}

func (c copier) project(ctx context.Context) error {
	if _, err := c.tx.ExecContext(ctx, `INSERT INTO project (id, state, mode, confirmation_level, custom_checkpoints, production_template, quality_policy,
		project_budget_ceiling, shot_budget_ceiling, draft_generation, supplied_photo_mode, style_preset, created_at)
		SELECT ?, 'VISUAL_DESIGN', 'auto', confirmation_level, custom_checkpoints, production_template, quality_policy,
		project_budget_ceiling, shot_budget_ceiling, draft_generation, supplied_photo_mode, style_preset, ? FROM project WHERE id = ?`, c.child, c.now, c.source); err != nil {
		return fmt.Errorf("insert project: %w", err)
	}
	if _, err := c.tx.ExecContext(ctx, `INSERT INTO project_policy (project_id, max_retries, max_generation_seconds, min_acceptance_score, min_axis_score)
		SELECT ?, max_retries, max_generation_seconds, min_acceptance_score, min_axis_score FROM project_policy WHERE project_id = ?`, c.child, c.source); err != nil {
		return fmt.Errorf("copy project policy: %w", err)
	}
	if _, err := c.tx.ExecContext(ctx, `INSERT INTO project_judge_feature (project_id, audio_judge, replan, repair_memory)
		SELECT ?, audio_judge, replan, repair_memory FROM project_judge_feature WHERE project_id = ?`, c.child, c.source); err != nil {
		return fmt.Errorf("copy judge features: %w", err)
	}
	if err := c.assets(ctx); err != nil {
		return err
	}
	if err := c.brief(ctx); err != nil {
		return err
	}
	for _, t := range entityTables {
		if err := c.rows(ctx, t); err != nil {
			return fmt.Errorf("copy %s: %w", t.name, err)
		}
	}
	if err := c.locks(ctx); err != nil {
		return fmt.Errorf("copy lock: %w", err)
	}
	return nil
}

// locks copies the LOCKs of what was copied: those of the trunk entities and those of the Project itself (Story, Music and Camera,
// whose target is the Project). The source has no Shot the copy would have.
func (c copier) locks(ctx context.Context) error {
	rows, err := c.tx.QueryContext(ctx, `SELECT id, target_id FROM lock WHERE project_id = ?`, c.source)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	targets := map[string]string{}
	for rows.Next() {
		var id, target string
		if err := rows.Scan(&id, &target); err != nil {
			return err
		}
		targets[id] = target
	}
	if err := rows.Err(); err != nil {
		return err
	}
	c.ids[c.source] = c.child
	for id, target := range targets {
		to, ok := c.ids[target]
		if !ok {
			continue
		}
		if _, err := c.tx.ExecContext(ctx, `INSERT INTO lock (id, project_id, target_type, target_id, parameter_name, mode, value)
			SELECT ?, ?, target_type, ?, parameter_name, mode, value FROM lock WHERE id = ?`, domain.NewID(), c.child, to, id); err != nil {
			return err
		}
	}
	return nil
}

// assets copies every asset the Brief, the Library and the World entities of the source point at.
func (c copier) assets(ctx context.Context) error {
	rows, err := c.tx.QueryContext(ctx, `SELECT id FROM asset WHERE project_id = ?1 AND (
		id IN (SELECT asset_id FROM reference_item WHERE project_id = ?1)
		OR id IN (SELECT face_reference_asset_id FROM character WHERE project_id = ?1 UNION SELECT body_reference_asset_id FROM character WHERE project_id = ?1
			UNION SELECT geometry_reference_asset_id FROM product WHERE project_id = ?1 UNION SELECT label_reference_asset_id FROM product WHERE project_id = ?1
			UNION SELECT layout_reference_asset_id FROM location WHERE project_id = ?1)
		OR id IN (SELECT j.value FROM brief b, json_tree(b.content) j WHERE b.project_id = ?1 AND j.type = 'text'))`, c.source)
	if err != nil {
		return err
	}
	ids, err := column(rows)
	if err != nil {
		return err
	}
	for _, id := range ids {
		c.ids[id] = domain.NewID()
		if _, err := c.tx.ExecContext(ctx, `INSERT INTO asset (id, project_id, type, file_path, mime_type, size_bytes, created_at)
			SELECT ?, ?, type, file_path, mime_type, size_bytes, ? FROM asset WHERE id = ?`, c.ids[id], c.child, c.now, id); err != nil {
			return fmt.Errorf("copy asset: %w", err)
		}
	}
	return nil
}

func (c copier) brief(ctx context.Context) error {
	var raw string
	if err := c.tx.QueryRowContext(ctx, `SELECT content FROM brief WHERE project_id = ?`, c.source).Scan(&raw); err != nil {
		return fmt.Errorf("read brief: %w", err)
	}
	var b domain.Brief
	if err := json.Unmarshal([]byte(raw), &b); err != nil {
		return fmt.Errorf("decode brief: %w", err)
	}
	for _, list := range [][]string{b.Assets, b.References} {
		for i, id := range list {
			if to, ok := c.ids[id]; ok {
				list[i] = to
			}
		}
	}
	content, err := json.Marshal(b)
	if err != nil {
		return err
	}
	_, err = c.tx.ExecContext(ctx, `INSERT INTO brief (id, project_id, content, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		domain.NewID(), c.child, string(content), c.now, c.now)
	return err
}

// entityTable is a table whose rows of the source Project are copied; columns are copied as they are, assetColumns are remapped.
type entityTable struct {
	name, where           string
	columns, assetColumns []string
}

var entityTables = []entityTable{
	{name: "character", where: "branch_id IS NULL", columns: []string{"name", "hairstyle", "wardrobe", "voice", "personality", "emotion", "position", "current_action", "voice_reference", "draft"},
		assetColumns: []string{"face_reference_asset_id", "body_reference_asset_id"}},
	{name: "product", where: "branch_id IS NULL", columns: []string{"name", "material", "orientation", "condition"},
		assetColumns: []string{"geometry_reference_asset_id", "label_reference_asset_id"}},
	{name: "location", where: "branch_id IS NULL", columns: []string{"name", "time", "lighting_state", "weather"}, assetColumns: []string{"layout_reference_asset_id"}},
	{name: "reference_item", where: "1", columns: []string{"kind", "name", "tags", "source", "created_at"}, assetColumns: []string{"asset_id"}},
	{name: "brand_constraint", where: "1", columns: []string{"type", "enforcement_level", "value", "created_at"}},
	{name: "voice_clone", where: "1", columns: []string{"speaker", "name", "voice_id", "created_at"}},
}

// rows copies the rows of t under new ids. The table and column names are the constants above.
func (c copier) rows(ctx context.Context, t entityTable) error {
	found, err := c.tx.QueryContext(ctx, "SELECT id FROM "+t.name+" WHERE project_id = ? AND "+t.where+" ORDER BY rowid", c.source) // #nosec G202 -- constants
	if err != nil {
		return err
	}
	ids, err := column(found)
	if err != nil {
		return err
	}
	for _, id := range ids {
		c.ids[id] = domain.NewID()
		cols, values, args := "id, project_id", "?, ?", []any{c.ids[id], c.child}
		for _, col := range t.columns {
			cols, values = cols+", "+col, values+", "+col
		}
		for _, col := range t.assetColumns {
			var old sql.NullString
			if err := c.tx.QueryRowContext(ctx, "SELECT "+col+" FROM "+t.name+" WHERE id = ?", id).Scan(&old); err != nil { // #nosec G202 -- constants
				return err
			}
			cols, values = cols+", "+col, values+", ?"
			if to, ok := c.ids[old.String]; ok {
				args = append(args, to)
			} else {
				args = append(args, nil)
			}
		}
		query := "INSERT INTO " + t.name + " (" + cols + ") SELECT " + values + " FROM " + t.name + " WHERE id = ?" // #nosec G202 -- constants
		if _, err := c.tx.ExecContext(ctx, query, append(args, id)...); err != nil {
			return err
		}
	}
	return nil
}

func column(rows *sql.Rows) ([]string, error) {
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
