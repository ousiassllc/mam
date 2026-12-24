// Package judgehistory reads the Editor Judge results of a series of Edit Timeline versions. It sits beside the per-aggregate repositories
// of the parent package, which are over their line limit.
package judgehistory

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Recent returns the verdict and findings of the newest limit results over all versions of the trunk (branchID "") or of the Branch of
// the Project, newest first.
func Recent(ctx context.Context, db *repository.DB, projectID, branchID string, limit int) ([]domain.EditorJudgeResult, error) {
	rows, err := db.Reader().QueryContext(ctx,
		`SELECT r.result, r.findings FROM editor_judge_result r
		 JOIN edit_timeline_version v ON v.id = r.edit_timeline_version_id
		 WHERE v.project_id = ? AND COALESCE(v.branch_id, '') = ? ORDER BY r.created_at DESC, r.rowid DESC LIMIT ?`, projectID, branchID, limit)
	if err != nil {
		return nil, fmt.Errorf("list editor judge results: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.EditorJudgeResult
	for rows.Next() {
		var (
			res domain.EditorJudgeResult
			raw string
		)
		if err := rows.Scan(&res.Verdict, &raw); err != nil {
			return nil, fmt.Errorf("scan editor judge result: %w", err)
		}
		if err := json.Unmarshal([]byte(raw), &res.Findings); err != nil {
			return nil, fmt.Errorf("decode findings: %w", err)
		}
		out = append(out, res)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list editor judge results: %w", err)
	}
	return out, nil
}
