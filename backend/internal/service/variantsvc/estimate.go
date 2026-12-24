package variantsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/ousiassllc/mam/backend/internal/agent/genplan"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
)

// EstimateLine is the estimate of one chosen pattern that waits for the confirmation.
type EstimateLine struct {
	VariantID string `json:"variant_id"`
	Label     string `json:"label"`
	ProjectID string `json:"project_id"`
	// Planned is whether its Scene / Shot plan exists; the rest is zero until then.
	Planned  bool     `json:"planned"`
	Shots    int      `json:"shots"`
	Takes    int      `json:"takes"`
	USD      float64  `json:"usd"`
	Unknown  bool     `json:"unknown"`
	Unpriced []string `json:"unpriced,omitempty"`
}

// Estimate is the combined estimate of the patterns that wait for the confirmation (the most they can cost: the Reference Packs and every
// Take of every Shot; audio is not part of it).
type Estimate struct {
	Lines    []EstimateLine `json:"lines"`
	TotalUSD float64        `json:"total_usd"`
	Unknown  bool           `json:"unknown"`
	// Ready is whether every pattern is planned, so the total is the whole of it.
	Ready bool `json:"ready"`
	// CeilingUSD is the source Project's budget ceiling (nil: none) and AvailableUSD what is left of it for these patterns.
	CeilingUSD   *float64 `json:"ceiling_usd,omitempty"`
	AvailableUSD *float64 `json:"available_usd,omitempty"`
	// OverBudget says why the patterns do not fit the Project or Shot budget ceiling ("" when they do).
	OverBudget string `json:"over_budget,omitempty"`
	// Token names exactly this estimate; Confirm takes it, so nothing starts on an estimate the user did not see.
	Token string `json:"token,omitempty"`

	members int // how many patterns the set holds: the headroom of the ceiling is shared among them
}

// Free reports whether nothing of it costs money.
func (e Estimate) Free() bool { return e.TotalUSD == 0 && !e.Unknown }

// Estimate is the combined estimate of the chosen patterns of the newest set that are not confirmed yet.
func (s *Service) Estimate(ctx context.Context, projectID string) (Estimate, error) {
	set, err := s.repo.LatestSet(ctx, projectID)
	if errors.Is(err, repository.ErrNotFound) {
		return Estimate{}, conflict("案がまだありません")
	}
	if err != nil {
		return Estimate{}, err
	}
	var waiting []variantrepo.Variant
	for _, v := range set.Variants {
		if v.ChildProjectID != "" && v.ConfirmedAt == nil {
			waiting = append(waiting, v)
		}
	}
	return s.estimate(ctx, projectID, len(set.Variants), waiting)
}

func (s *Service) estimate(ctx context.Context, sourceID string, members int, waiting []variantrepo.Variant) (Estimate, error) {
	builder, err := s.builder()
	if err != nil {
		return Estimate{}, err
	}
	e := Estimate{Lines: []EstimateLine{}, Ready: true, members: members}
	budget, err := s.gens.Budget(ctx, sourceID, "")
	if err != nil {
		return Estimate{}, notFound(err)
	}
	var shotNeed float64
	var plans []genplan.Line
	for _, v := range waiting {
		line := EstimateLine{VariantID: v.ID, Label: v.Label(), ProjectID: v.ChildProjectID}
		has, err := s.plans.HasScenes(ctx, v.ChildProjectID)
		if err != nil {
			return Estimate{}, err
		}
		if has {
			plan, err := builder.Build(ctx, v.ChildProjectID, nil)
			if err != nil {
				return Estimate{}, err
			}
			total := plan.Total()
			line.Planned, line.Shots, line.USD, line.Unknown, line.Unpriced = true, len(plan.Lines), total.USD, total.Unknown, plan.Unpriced
			for _, l := range plan.Lines {
				line.Takes += l.Takes
			}
			shotNeed = max(shotNeed, plan.Overrun().ShotNeed)
			plans = append(plans, plan.Lines...)
		}
		e.Ready = e.Ready && line.Planned
		e.TotalUSD += line.USD
		e.Unknown = e.Unknown || line.Unknown
		e.Lines = append(e.Lines, line)
	}
	if budget.ProjectCeiling != nil {
		given, err := s.repo.Allocated(ctx, sourceID)
		if err != nil {
			return Estimate{}, err
		}
		available := max(*budget.ProjectCeiling-budget.ProjectSpent-given, 0)
		e.CeilingUSD, e.AvailableUSD = budget.ProjectCeiling, &available
		if e.TotalUSD > available+1e-9 {
			e.OverBudget = fmt.Sprintf("合計見積もり $%.2f が Project の予算上限の残り $%.2f を超えます。予算上限を上げるか、生成する案を減らしてください", e.TotalUSD, available)
		}
	}
	if e.OverBudget == "" && shotNeed > 0 {
		e.OverBudget = fmt.Sprintf("Shot の予算上限を超える Shot があります（必要額 $%.2f）。Shot の予算上限を上げるか、Quality Policy を下げてください", shotNeed)
	}
	if e.Ready && len(e.Lines) > 0 {
		raw, err := json.Marshal(struct {
			Lines []genplan.Line
			Of    []EstimateLine
		}{plans, e.Lines})
		if err != nil {
			return Estimate{}, err
		}
		sum := sha256.Sum256(raw)
		e.Token = hex.EncodeToString(sum[:16])
	}
	return e, nil
}

// Confirm lets the patterns of the estimate named by token start generating. It is refused while a pattern is still being planned, when
// the estimate changed since it was shown and when it does not fit the budget ceilings.
func (s *Service) Confirm(ctx context.Context, projectID, token string) (View, error) {
	e, err := s.Estimate(ctx, projectID)
	if err != nil {
		return View{}, err
	}
	switch {
	case len(e.Lines) == 0:
		return View{}, conflict("確認を待っている案はありません")
	case !e.Ready:
		return View{}, conflict("Scene / Shot の計画が終わっていない案があります。終わってから確認してください")
	case e.Token != token:
		return View{}, conflict("見積もりが変わりました。表示し直して確認してください")
	case e.OverBudget != "":
		return View{}, conflict("%s", e.OverBudget)
	}
	for _, line := range e.Lines {
		if err := s.repo.Confirm(ctx, line.VariantID, e.share(line)); err != nil {
			return View{}, err
		}
		s.d.Kick(ctx, line.ProjectID)
	}
	return s.View(ctx, projectID)
}

// share is the Project budget ceiling a variant Project gets: its estimate and an equal part of the headroom for retries, so that the
// patterns together never pass the source Project's ceiling; nil when there is none.
func (e Estimate) share(line EstimateLine) *float64 {
	if e.AvailableUSD == nil {
		return nil
	}
	v := line.USD + max(*e.AvailableUSD-e.TotalUSD, 0)/float64(max(e.members, 1))
	return &v
}

// Hold is the orchestrator's stages.Hold: a Project whose patterns were proposed does not plan by itself, and a variant Project whose
// plan costs money (or an unknown amount) does not start generating before Confirm. A plan that costs nothing is confirmed here: local
// generations are only queued behind each other (the GPU gate).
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
	set, err := s.repo.LatestSet(ctx, source)
	if err != nil {
		return true, err
	}
	e, err := s.estimate(ctx, source, len(set.Variants), []variantrepo.Variant{v})
	if errors.Is(err, ErrUnavailable) {
		return true, nil
	}
	if err != nil || !e.Free() || e.OverBudget != "" {
		return true, err
	}
	return false, s.repo.Confirm(ctx, v.ID, e.share(e.Lines[0]))
}
