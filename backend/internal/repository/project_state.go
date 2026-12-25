package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

// ErrInvalidTransition is returned when a Core State Machine move is not allowed (spec/spec.md §22).
var ErrInvalidTransition = errors.New("repository: invalid state transition")

// Transition moves the Project to another Core State Machine state and persists it.
// Moving to the current state is a no-op. Any other move MUST be allowed by
// domain.CanTransition, otherwise ErrInvalidTransition is returned and nothing changes.
// It returns ErrNotFound when the Project does not exist.
func (r *ProjectRepository) Transition(ctx context.Context, projectID string, to domain.ProjectState) error {
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		var from domain.ProjectState
		err := tx.QueryRowContext(ctx, `SELECT state FROM project WHERE id = ?`, projectID).Scan(&from)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if from == to {
			return nil
		}
		if !domain.CanTransition(from, to) {
			return fmt.Errorf("%w: %s -> %s", ErrInvalidTransition, from, to)
		}
		_, err = tx.ExecContext(ctx, `UPDATE project SET state = ? WHERE id = ?`, to, projectID)
		return err
	})
	if err != nil {
		return fmt.Errorf("transition project: %w", err)
	}
	return nil
}

// StartShot moves the Shot to GENERATING unless it already is (or is being repaired). It reports
// whether this call made the move, so that two requests never generate the same Shot at once.
func (r *GenerationRepository) StartShot(ctx context.Context, shotID string) (bool, error) {
	return r.claimShot(ctx, shotID, domain.ShotGenerating)
}

// StartRepair moves the Shot to REPAIRING unless it is being generated or repaired. It reports
// whether this call made the move, so that a Shot is never repaired twice at once.
func (r *GenerationRepository) StartRepair(ctx context.Context, shotID string) (bool, error) {
	return r.claimShot(ctx, shotID, domain.ShotRepairing)
}

func (r *GenerationRepository) claimShot(ctx context.Context, shotID string, state domain.ShotState) (bool, error) {
	var started bool
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE shot SET state = ? WHERE id = ? AND state NOT IN (?, ?)`,
			state, shotID, domain.ShotGenerating, domain.ShotRepairing)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		started = n > 0
		return err
	})
	if err != nil {
		return false, fmt.Errorf("claim shot: %w", err)
	}
	return started, nil
}

// SetShotState sets the sub-state of the Shot. It returns ErrNotFound for an unknown Shot.
func (r *GenerationRepository) SetShotState(ctx context.Context, shotID string, state domain.ShotState) error {
	return r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE shot SET state = ? WHERE id = ?`, state, shotID)
		if err != nil {
			return fmt.Errorf("set shot state: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ResetStaleShots puts Shots that are GENERATING, REPAIRING or JUDGING back to PLANNING. It is called
// at start-up, before any job runs: after an abnormal termination no generation, repair or judging is
// in flight. A Shot with a queued generate or repair job keeps its state: that job did not start
// before the restart and will run, and releasing the Shot would let a second one be queued for it (a
// double paid generation). The generate and repair jobs that were running are failed afterwards (they
// are not resumable), so their Shots are released here. A JUDGING Shot also keeps its state while a
// judge job is running, because the queue runs a judge job again (it is resumable) or fails it.
//
// It MUST run twice: before the job queue resolves the running jobs (Queue.Recover) and after. The
// second run releases the Shots whose judge job the queue failed (attempts used up, no handler) or
// whose queued job it failed for lack of a handler: no handler of theirs runs to release them.
func (r *GenerationRepository) ResetStaleShots(ctx context.Context) (int, error) {
	var n int64
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx,
			`UPDATE shot SET state = ?
			  WHERE (state IN (?, ?) AND NOT EXISTS (SELECT 1 FROM job WHERE kind IN (?, ?) AND status = ? AND json_extract(payload, '$.shot_id') = shot.id))
			     OR (state = ? AND NOT EXISTS (SELECT 1 FROM job WHERE kind = ? AND status IN (?, ?) AND json_extract(payload, '$.shot_id') = shot.id))`,
			domain.ShotPlanning,
			domain.ShotGenerating, domain.ShotRepairing, domain.JobGenerate, domain.JobRepair, domain.JobQueued,
			domain.ShotJudging, domain.JobJudge, domain.JobQueued, domain.JobRunning)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	return int(n), err
}
