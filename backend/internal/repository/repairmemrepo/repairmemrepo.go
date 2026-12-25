// Package repairmemrepo reads the past repairs of a Project with their outcomes. It adds no table: the
// memory is what repair_action and judge_result already record.
package repairmemrepo

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// maxAttempts bounds how far back the memory goes.
const maxAttempts = 200

// Attempts returns the repairs of the Project whose Take has been judged, newest first.
func Attempts(ctx context.Context, db *repository.DB, projectID string) ([]domain.RepairAttempt, error) {
	rows, err := db.Reader().QueryContext(ctx,
		`SELECT ra.action_type, ra.instructions, jr.issues, after.issues
		 FROM repair_action ra
		 JOIN judge_result jr ON jr.id = ra.judge_result_id
		 JOIN take t ON t.id = jr.take_id
		 JOIN prompt_version pv ON pv.id = t.prompt_version_id
		 JOIN shot sh ON sh.id = pv.shot_id
		 JOIN scene s ON s.id = sh.scene_id
		 JOIN judge_result after ON after.id = (SELECT id FROM judge_result WHERE take_id = ra.resulting_take_id ORDER BY created_at DESC, rowid DESC LIMIT 1)
		 WHERE s.project_id = ? ORDER BY ra.created_at DESC, ra.rowid DESC LIMIT ?`, projectID, maxAttempts)
	if err != nil {
		return nil, fmt.Errorf("list past repairs: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.RepairAttempt
	for rows.Next() {
		var (
			a                  domain.RepairAttempt
			ins, before, after string
			instructions       domain.RepairInstructions
		)
		if err := rows.Scan(&a.Action, &ins, &before, &after); err != nil {
			return nil, fmt.Errorf("scan past repair: %w", err)
		}
		for _, c := range []struct {
			raw string
			to  any
		}{{ins, &instructions}, {before, &a.Before}, {after, &a.After}} {
			if err := json.Unmarshal([]byte(c.raw), c.to); err != nil {
				return nil, fmt.Errorf("decode past repair: %w", err)
			}
		}
		a.Instructions = instructions.Instructions
		out = append(out, a)
	}
	return out, rows.Err()
}
