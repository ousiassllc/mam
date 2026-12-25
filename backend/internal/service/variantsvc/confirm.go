package variantsvc

import (
	"context"
	"errors"
	"sync"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
)

// Confirm lets the patterns of the estimate of variantIDs (nil: every waiting one), named by token, start generating. It is refused
// while one of them is still being planned, when the estimate changed since it was shown and when it does not fit the budget ceilings.
func (s *Service) Confirm(ctx context.Context, projectID string, variantIDs []string, token string) (View, error) {
	confirmed, err := s.confirm(ctx, projectID, variantIDs, token)
	// Kicked outside the budget lock: the pipeline asks Hold, which takes it.
	for _, id := range confirmed {
		s.d.Kick(ctx, id)
	}
	if err != nil {
		return View{}, err
	}
	return s.View(ctx, projectID)
}

// lockBudget serializes, per source Project, everything from reading what is left of its budget to allocating a part of it.
func (s *Service) lockBudget(sourceID string) (unlock func()) {
	m, _ := s.budgets.LoadOrStore(sourceID, &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// confirm is Confirm under the budget lock; it returns the Projects it confirmed, also on an error.
func (s *Service) confirm(ctx context.Context, projectID string, variantIDs []string, token string) ([]string, error) {
	defer s.lockBudget(projectID)()
	e, err := s.Estimate(ctx, projectID, variantIDs)
	if err != nil {
		return nil, err
	}
	included := e.Lines[:0:0]
	for _, line := range e.Lines {
		if line.Included {
			included = append(included, line)
		}
	}
	switch {
	case len(included) == 0:
		return nil, conflict("確認を待っている案はありません")
	case !e.Ready:
		return nil, conflict("Scene / Shot の計画が終わっていない案があります。終わってから確認するか、その案を見積もりから外してください")
	case e.Token != token:
		return nil, conflict("見積もりが変わりました。表示し直して確認してください")
	case e.OverBudget != "":
		return nil, conflict("%s", e.OverBudget)
	}
	var confirmed []string
	for _, line := range included {
		if err := s.repo.Confirm(ctx, line.VariantID, e.share(line)); err != nil {
			return confirmed, err
		}
		confirmed = append(confirmed, line.ProjectID)
	}
	return confirmed, nil
}

// share is the Project budget ceiling a variant Project gets: its estimate and an equal part of the headroom for retries, so that the
// patterns together never pass the source Project's ceiling; nil when there is none. A pattern that costs nothing gets none of it.
func (e Estimate) share(line EstimateLine) *float64 {
	if e.AvailableUSD == nil {
		return nil
	}
	var v float64
	if line.USD > 0 || line.Unknown {
		free, paid := 0, 0
		for _, l := range e.Lines {
			switch {
			case !l.Included:
			case l.USD > 0 || l.Unknown:
				paid++
			default:
				free++
			}
		}
		v = line.USD + max(*e.AvailableUSD-e.TotalUSD, 0)/float64(max(e.members-free, paid, 1))
	}
	return &v
}

// Hold is the orchestrator's stages.Hold: a Project whose patterns were proposed does not plan by itself, and a variant Project whose
// plan costs money (or an unknown amount), paid audio included, does not start generating before Confirm. A plan that costs nothing is
// confirmed here: local generations are only queued behind each other (the GPU gate).
func (s *Service) Hold(ctx context.Context, p domain.Project, hasScenes bool) (bool, error) {
	v, source, err := s.repo.ByChild(ctx, p.ID)
	if errors.Is(err, repository.ErrNotFound) {
		if hasScenes {
			return false, nil
		}
		return s.repo.HasSet(ctx, p.ID)
	}
	if err != nil || v.ConfirmedAt != nil || !hasScenes {
		return false, err
	}
	defer s.lockBudget(source)()
	// Read again under the lock: a Confirm may have allocated it while this waited.
	if v, _, err = s.repo.ByChild(ctx, p.ID); err != nil || v.ConfirmedAt != nil {
		return false, err
	}
	set, err := s.repo.LatestSet(ctx, source)
	if err != nil {
		return true, err
	}
	e, err := s.estimate(ctx, source, set, []variantrepo.Variant{v}, nil)
	if errors.Is(err, ErrUnavailable) {
		return true, nil
	}
	if err != nil || !e.Free() || e.OverBudget != "" {
		return true, err
	}
	return false, s.repo.Confirm(ctx, v.ID, e.share(e.Lines[0]))
}
