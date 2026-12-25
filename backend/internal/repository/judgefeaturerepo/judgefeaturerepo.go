// Package judgefeaturerepo persists the judgefeature.Features of a Project.
package judgefeaturerepo

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain/judgefeature"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Repository reads and writes through DB.
type Repository struct{ db *repository.DB }

// New returns a Repository backed by db.
func New(db *repository.DB) *Repository { return &Repository{db: db} }

// Get returns the features of the Project (all off when it has no setting) or repository.ErrNotFound.
func (r *Repository) Get(ctx context.Context, projectID string) (judgefeature.Features, error) {
	var f judgefeature.Features
	err := r.db.Reader().QueryRowContext(ctx,
		`SELECT COALESCE(f.audio_judge, 0), COALESCE(f.replan, 0), COALESCE(f.repair_memory, 0)
		 FROM project p LEFT JOIN project_judge_feature f ON f.project_id = p.id WHERE p.id = ?`, projectID).
		Scan(&f.AudioJudge, &f.Replan, &f.RepairMemory)
	if errors.Is(err, sql.ErrNoRows) {
		return f, repository.ErrNotFound
	}
	if err != nil {
		return f, fmt.Errorf("get judge features: %w", err)
	}
	return f, nil
}

// Set stores the features of the Project, or returns repository.ErrNotFound. Switching Replan on
// marks the Takes the Shots already use as looked at: only what is adopted from now on is replanned.
func (r *Repository) Set(ctx context.Context, projectID string, f judgefeature.Features) error {
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		var replanWas bool
		err := tx.QueryRowContext(ctx,
			`SELECT COALESCE(f.replan, 0) FROM project p LEFT JOIN project_judge_feature f ON f.project_id = p.id WHERE p.id = ?`, projectID).
			Scan(&replanWas)
		if errors.Is(err, sql.ErrNoRows) {
			return repository.ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO project_judge_feature (project_id, audio_judge, replan, repair_memory) VALUES (?, ?, ?, ?)
			 ON CONFLICT (project_id) DO UPDATE SET audio_judge = excluded.audio_judge, replan = excluded.replan, repair_memory = excluded.repair_memory`,
			projectID, f.AudioJudge, f.Replan, f.RepairMemory); err != nil {
			return err
		}
		if !f.Replan || replanWas {
			return nil
		}
		_, err = tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO replan_proposal (id, project_id, shot_id, take_id, status, created_at)
			 SELECT lower(hex(randomblob(16))), s.project_id, sh.id, sh.selected_take_id, 'none', strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			 FROM shot sh JOIN scene s ON s.id = sh.scene_id WHERE s.project_id = ? AND sh.selected_take_id IS NOT NULL`, projectID)
		return err
	})
	if err != nil {
		return fmt.Errorf("set judge features: %w", err)
	}
	return nil
}
