// Package gencancel cancels the generation or repair of one Shot (spec/architecture/local-models.md §4.13).
package gencancel

import (
	"context"
	"encoding/json"

	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// Queue ends queued and running jobs. *jobqueue.Queue implements it.
type Queue interface {
	Cancel(ctx context.Context, kind domain.JobKind, match func(payload []byte) bool) ([]domain.Job, error)
}

// Canceller cancels generations in Queue.
type Canceller struct{ Queue Queue }

// Cancel ends the generation (Takes, Candidates or Reference Pack) and the repair of the Shot, queued or running, and no other
// job: the model call that runs is cancelled on its server by its own id, and the Shot goes back to PLANNING. Takes that were
// made stay. It returns the ids of the cancelled jobs.
func (c Canceller) Cancel(ctx context.Context, shotID string) ([]string, error) {
	match := func(raw []byte) bool {
		var p struct {
			ShotID string `json:"shot_id"`
		}
		return json.Unmarshal(raw, &p) == nil && p.ShotID == shotID
	}
	ids := []string{}
	for _, kind := range []domain.JobKind{domain.JobGenerate, domain.JobRepair} {
		jobs, err := c.Queue.Cancel(ctx, kind, match)
		for _, j := range jobs {
			ids = append(ids, j.ID)
		}
		if err != nil {
			return ids, err
		}
	}
	if len(ids) == 0 {
		return ids, apperr.New(apperr.CodeConflict).WithCause("この Shot には、取り消せる生成・Repair（実行中・順番待ち）がありません。")
	}
	return ids, nil
}
