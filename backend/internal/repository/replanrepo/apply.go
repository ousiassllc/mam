package replanrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/replan"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

var timeNow = time.Now

// Apply judges the edits of one Shot as it is now (the LOCKs and the values included) and returns the Shot with them.
type Apply func(shot domain.Shot, sceneObjective string, locks, projectLocks domain.ParameterLocks, world domain.LockSet, edits []replan.Edit) replan.Result

// Resolution is what answering a proposal did.
type Resolution struct{ Applied, Skipped []replan.Edit }

// Resolve answers a pending proposal. Rejecting changes no Shot. Approving writes the edits into the
// Shots in one transaction: the LOCKs and the values are judged again on the data being written
// (apply), and the edits of a Shot that is being generated or repaired, or of every Shot
// once the Take is no longer the adopted one, are left out. It returns repository.ErrNotFound for an
// unknown proposal and repository.ErrConflict for one that was answered or superseded.
func (r *Repository) Resolve(ctx context.Context, id string, approve bool, judge Apply) (Resolution, error) {
	var res Resolution
	err := r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		p, err := read(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.Status != replan.StatusPending {
			return repository.ErrConflict
		}
		status := replan.StatusRejected
		if approve {
			status = replan.StatusApplied
			if res, err = write(ctx, tx, p, judge); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE replan_proposal SET status = ?, resolved_at = ? WHERE id = ?`, status, repository.FormatTime(timeNow()), id)
		return err
	})
	if errors.Is(err, repository.ErrNotFound) || errors.Is(err, repository.ErrConflict) {
		return Resolution{}, err
	}
	if err != nil {
		return Resolution{}, fmt.Errorf("resolve replan proposal: %w", err)
	}
	return res, nil
}

func write(ctx context.Context, tx *sql.Tx, p replan.Proposal, judge Apply) (Resolution, error) {
	var res Resolution
	var adopted string
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(selected_take_id, '') FROM shot WHERE id = ?`, p.ShotID).Scan(&adopted); err != nil {
		return res, err
	}
	if adopted != p.TakeID {
		res.Skipped = p.Edits
		return res, nil
	}
	projectLocks, err := locks(ctx, tx, string(domain.ParamStory), p.ProjectID)
	if err != nil {
		return res, err
	}
	world, err := worldLocks(ctx, tx, p.ProjectID)
	if err != nil {
		return res, err
	}
	var shotIDs []string
	for _, e := range p.Edits {
		if !slices.Contains(shotIDs, e.ShotID) {
			shotIDs = append(shotIDs, e.ShotID)
		}
	}
	for _, shotID := range shotIDs {
		edits := slices.DeleteFunc(slices.Clone(p.Edits), func(e replan.Edit) bool { return e.ShotID != shotID })
		t, err := readShot(ctx, tx, shotID)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && t.state.Busy()) {
			res.Skipped = append(res.Skipped, edits...)
			continue
		}
		if err != nil {
			return res, err
		}
		shotLocks, err := locks(ctx, tx, domain.LockTargetShot, shotID)
		if err != nil {
			return res, err
		}
		r := judge(t.shot, t.sceneObjective, shotLocks, projectLocks, world, edits)
		res.Applied, res.Skipped = append(res.Applied, r.Applied...), append(res.Skipped, r.Skipped...)
		if len(r.Applied) == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE shot SET objective = ?, duration_seconds = ?, shot_spec = ? WHERE id = ?`,
			r.Objective, r.Duration, string(r.ShotSpec), shotID); err != nil {
			return res, err
		}
		if r.SceneObjective != t.sceneObjective {
			if _, err := tx.ExecContext(ctx, `UPDATE scene SET objective = ? WHERE id = ?`, r.SceneObjective, t.shot.SceneID); err != nil {
				return res, err
			}
		}
	}
	return res, nil
}

type shotNow struct {
	shot           domain.Shot
	sceneObjective string
	state          domain.ShotState
}

func readShot(ctx context.Context, tx *sql.Tx, shotID string) (shotNow, error) {
	var (
		t    shotNow
		spec string
	)
	err := tx.QueryRowContext(ctx,
		`SELECT sh.scene_id, COALESCE(sh.objective, ''), COALESCE(sh.duration_seconds, 0), sh.shot_spec, sh.state, COALESCE(s.objective, '')
		 FROM shot sh JOIN scene s ON s.id = sh.scene_id WHERE sh.id = ?`, shotID).
		Scan(&t.shot.SceneID, &t.shot.Objective, &t.shot.Duration, &spec, &t.state, &t.sceneObjective)
	t.shot.ID, t.shot.ShotSpec = shotID, json.RawMessage(spec)
	return t, err
}

func locks(ctx context.Context, tx *sql.Tx, targetType, targetID string) (domain.ParameterLocks, error) {
	rows, err := tx.QueryContext(ctx, `SELECT parameter_name, mode FROM lock WHERE target_type = ? AND target_id = ?`, targetType, targetID)
	if err != nil {
		return nil, fmt.Errorf("read locks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := domain.ParameterLocks{}
	for rows.Next() {
		var (
			name domain.LockParameter
			mode domain.LockMode
		)
		if err := rows.Scan(&name, &mode); err != nil {
			return nil, fmt.Errorf("scan lock: %w", err)
		}
		out[name] = domain.LockSetting{Mode: mode}
	}
	return out, rows.Err()
}

// worldLocks reads the LOCKed (and MANUAL) attributes of the Project's World State, in the transaction that writes.
func worldLocks(ctx context.Context, tx *sql.Tx, projectID string) (domain.LockSet, error) {
	rows, err := tx.QueryContext(ctx, `SELECT target_type, target_id, parameter_name FROM lock WHERE project_id = ? AND mode <> 'auto'`, projectID)
	if err != nil {
		return nil, fmt.Errorf("read world locks: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := domain.LockSet{}
	for rows.Next() {
		var k domain.LockKey
		if err := rows.Scan(&k.Target, &k.ID, &k.Field); err != nil {
			return nil, fmt.Errorf("scan world lock: %w", err)
		}
		if k.Target.IsSingleton() {
			k.ID = ""
		}
		out[k] = struct{}{}
	}
	return out, rows.Err()
}
