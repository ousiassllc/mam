// Package gencancel cancels the generation of one Shot (spec/architecture/local-models.md §4.13).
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

// Cancel ends the generation (Takes, Candidates or Reference Pack) of the Shot, queued or running, and no other: the model
// call that runs is cancelled on its server by its own id, and the Shot goes back to PLANNING. Takes that were made stay. It
// returns the ids of the cancelled jobs.
func (c Canceller) Cancel(ctx context.Context, shotID string) ([]string, error) {
	jobs, err := c.Queue.Cancel(ctx, domain.JobGenerate, func(raw []byte) bool {
		var p struct {
			ShotID string `json:"shot_id"`
		}
		return json.Unmarshal(raw, &p) == nil && p.ShotID == shotID
	})
	ids := make([]string, 0, len(jobs))
	for _, j := range jobs {
		ids = append(ids, j.ID)
	}
	if err == nil && len(ids) == 0 {
		err = apperr.New(apperr.CodeConflict).WithCause("この Shot には、取り消せる生成（実行中・順番待ち）がありません。")
	}
	return ids, err
}
