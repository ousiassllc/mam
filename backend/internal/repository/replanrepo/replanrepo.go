// Package replanrepo persists the replan proposals (replan_proposal) with their Approval cards, and
// writes an approved one into the following Shots.
package replanrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/replan"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// Repository reads and writes through DB.
type Repository struct{ db *repository.DB }

// New returns a Repository backed by db.
func New(db *repository.DB) *Repository { return &Repository{db: db} }

// Adopted is a Take a Shot uses that has not been looked at yet.
type Adopted struct{ ProjectID, ShotID, TakeID string }

// Unseen returns the adopted Takes of Projects with replanning on that have no proposal row, of Shots
// that are not being generated, repaired or judged.
func (r *Repository) Unseen(ctx context.Context) ([]Adopted, error) {
	rows, err := r.db.Reader().QueryContext(ctx,
		`SELECT s.project_id, sh.id, sh.selected_take_id FROM shot sh
		 JOIN scene s ON s.id = sh.scene_id
		 JOIN project_judge_feature f ON f.project_id = s.project_id AND f.replan = 1
		 WHERE sh.selected_take_id IS NOT NULL AND sh.state NOT IN (?, ?, ?)
		   AND NOT EXISTS (SELECT 1 FROM replan_proposal p WHERE p.shot_id = sh.id AND p.take_id = sh.selected_take_id AND p.status <> 'superseded')
		 ORDER BY s.order_index, sh.order_index`, domain.ShotGenerating, domain.ShotRepairing, domain.ShotJudging)
	if err != nil {
		return nil, fmt.Errorf("list adopted takes: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Adopted
	for rows.Next() {
		var a Adopted
		if err := rows.Scan(&a.ProjectID, &a.ShotID, &a.TakeID); err != nil {
			return nil, fmt.Errorf("scan adopted take: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Save stores the proposal and supersedes the pending ones of the same Shot, whose cards are closed. A
// pending proposal gets the Approval card (its Content is set by the caller), which does not block the
// Project. It returns the card and the IDs of the cards it closed.
func (r *Repository) Save(ctx context.Context, p replan.Proposal, card domain.ChatMessage) (domain.ChatMessage, []string, error) {
	var closed []string
	edits, err := json.Marshal(p.Edits)
	if err != nil {
		return card, nil, fmt.Errorf("encode replan edits: %w", err)
	}
	if p.Edits == nil {
		edits = []byte("[]")
	}
	now := repository.FormatTime(timeNow())
	err = r.db.Write(ctx, func(ctx context.Context, tx *sql.Tx) error {
		var err error
		if closed, err = closeCards(ctx, tx, p.ShotID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE replan_proposal SET status = ?, resolved_at = ? WHERE shot_id = ? AND status = ?`,
			replan.StatusSuperseded, now, p.ShotID, replan.StatusPending); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM replan_proposal WHERE shot_id = ? AND take_id = ?`, p.ShotID, p.TakeID); err != nil {
			return err
		}
		id := domain.NewID()
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO replan_proposal (id, project_id, shot_id, take_id, status, summary, edits, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			id, p.ProjectID, p.ShotID, p.TakeID, p.Status, p.Summary, string(edits), now); err != nil {
			return err
		}
		if p.Status != replan.StatusPending {
			return nil
		}
		card.ID, card.ProjectID = domain.NewID(), p.ProjectID
		card.Role, card.Kind = domain.RoleAssistant, domain.KindApproval
		card.RefType, card.RefID, card.ApprovalStatus = domain.RefReplan, id, domain.ApprovalPending
		_, err = tx.ExecContext(ctx,
			`INSERT INTO chat_message (id, project_id, role, kind, content, ref_type, ref_id, approval_status, attachment_asset_ids, created_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, '[]', ?)`,
			card.ID, card.ProjectID, card.Role, card.Kind, card.Content, card.RefType, card.RefID, card.ApprovalStatus, now)
		return err
	})
	if err != nil {
		return card, nil, fmt.Errorf("save replan proposal: %w", err)
	}
	return card, closed, nil
}

// closeCards answers the pending cards of the Shot's proposals: a newer adopted Take replaces them.
func closeCards(ctx context.Context, tx *sql.Tx, shotID string) ([]string, error) {
	rows, err := tx.QueryContext(ctx,
		`UPDATE chat_message SET approval_status = ? WHERE ref_type = ? AND approval_status = ?
		 AND ref_id IN (SELECT id FROM replan_proposal WHERE shot_id = ? AND status = ?) RETURNING id`,
		domain.ApprovalChangesRequested, domain.RefReplan, domain.ApprovalPending, shotID, replan.StatusPending)
	if err != nil {
		return nil, fmt.Errorf("close replan cards: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan closed card: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Get returns a proposal or repository.ErrNotFound.
func (r *Repository) Get(ctx context.Context, id string) (replan.Proposal, error) {
	return read(ctx, r.db.Reader(), id)
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func read(ctx context.Context, q queryer, id string) (replan.Proposal, error) {
	p := replan.Proposal{ID: id}
	var edits string
	err := q.QueryRowContext(ctx, `SELECT project_id, shot_id, take_id, status, summary, edits FROM replan_proposal WHERE id = ?`, id).
		Scan(&p.ProjectID, &p.ShotID, &p.TakeID, &p.Status, &p.Summary, &edits)
	if errors.Is(err, sql.ErrNoRows) {
		return p, repository.ErrNotFound
	}
	if err != nil {
		return p, fmt.Errorf("get replan proposal: %w", err)
	}
	if err := json.Unmarshal([]byte(edits), &p.Edits); err != nil {
		return p, fmt.Errorf("decode replan edits: %w", err)
	}
	return p, nil
}
