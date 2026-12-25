package variantsvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/genplan"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
	"github.com/ousiassllc/mam/backend/internal/service/audiosettings"
)

// EstimateLine is the estimate of one chosen pattern that waits for the confirmation.
type EstimateLine struct {
	VariantID string `json:"variant_id"`
	Label     string `json:"label"`
	Angle     string `json:"angle"`
	ProjectID string `json:"project_id"`
	// Earlier marks a pattern of a proposal before the newest one.
	Earlier bool `json:"earlier,omitempty"`
	// Included is whether it is part of the total and of the token: it was asked for and its planning did not fail.
	Included bool `json:"included"`
	// Failed is a planning that stopped without a plan: choosing the pattern again retries it.
	Failed bool `json:"failed,omitempty"`
	// Planned is whether its Scene / Shot plan exists; the rest is zero until then.
	Planned bool `json:"planned"`
	Shots   int  `json:"shots"`
	Takes   int  `json:"takes"`
	// USD is the whole of the pattern, AudioUSD the approximate part of it that is paid audio.
	USD      float64  `json:"usd"`
	AudioUSD float64  `json:"audio_usd,omitempty"`
	Unknown  bool     `json:"unknown"`
	Unpriced []string `json:"unpriced,omitempty"`
}

// Estimate is the combined estimate of the patterns that wait for the confirmation: the most the Reference Packs and every Take of
// every Shot can cost, and an approximation of the paid audio.
type Estimate struct {
	// Lines are all the waiting patterns; the totals are those of the Included ones.
	Lines    []EstimateLine `json:"lines"`
	TotalUSD float64        `json:"total_usd"`
	Unknown  bool           `json:"unknown"`
	// Ready is whether every included pattern is planned, so the total is the whole of it.
	Ready bool `json:"ready"`
	// CeilingUSD is the source Project's budget ceiling (nil: none) and AvailableUSD what is left of it for these patterns.
	CeilingUSD   *float64 `json:"ceiling_usd,omitempty"`
	AvailableUSD *float64 `json:"available_usd,omitempty"`
	// OverBudget says why the patterns do not fit the Project or Shot budget ceiling ("" when they do).
	OverBudget string `json:"over_budget,omitempty"`
	// Token names exactly this estimate; Confirm takes it, so nothing starts on an estimate the user did not see.
	Token string `json:"token,omitempty"`

	members int // how many patterns the newest set holds: the headroom of the ceiling is shared among them
}

// Free reports whether nothing of it costs money.
func (e Estimate) Free() bool { return e.TotalUSD == 0 && !e.Unknown }

// Estimate is the combined estimate of the patterns named by variantIDs (nil: every one) among those, of any proposal, that were
// chosen and are not confirmed yet.
func (s *Service) Estimate(ctx context.Context, projectID string, variantIDs []string) (Estimate, error) {
	set, err := s.repo.LatestSet(ctx, projectID)
	if errors.Is(err, repository.ErrNotFound) {
		return Estimate{}, conflict("案がまだありません")
	}
	if err != nil {
		return Estimate{}, err
	}
	waiting, err := s.repo.Waiting(ctx, projectID)
	if err != nil {
		return Estimate{}, err
	}
	for _, id := range variantIDs {
		if !slices.ContainsFunc(waiting, func(v variantrepo.Variant) bool { return v.ID == id }) {
			return Estimate{}, invalid("確認を待っていない案です: %s", id)
		}
	}
	return s.estimate(ctx, projectID, set, waiting, variantIDs)
}

func (s *Service) estimate(ctx context.Context, sourceID string, latest variantrepo.Set, waiting []variantrepo.Variant, only []string) (Estimate, error) {
	builder, err := s.builder()
	if err != nil {
		return Estimate{}, err
	}
	e := Estimate{Lines: []EstimateLine{}, Ready: true, members: len(latest.Variants)}
	budget, err := s.gens.Budget(ctx, sourceID, "")
	if err != nil {
		return Estimate{}, notFound(err)
	}
	var shotNeed float64
	var plans []genplan.Line
	var included []EstimateLine
	for _, v := range waiting {
		line := EstimateLine{VariantID: v.ID, Label: v.Label(), Angle: v.Angle, ProjectID: v.ChildProjectID, Earlier: v.SetID != latest.ID}
		has, err := s.plans.HasScenes(ctx, v.ChildProjectID)
		if err != nil {
			return Estimate{}, err
		}
		line.Failed = !has && s.d.Planning != nil && !s.d.Planning(v.ChildProjectID)
		line.Included = !line.Failed && (only == nil || slices.Contains(only, v.ID))
		var plan genplan.Plan
		if has {
			if plan, err = builder.Build(ctx, v.ChildProjectID, nil); err != nil {
				return Estimate{}, err
			}
			if line.AudioUSD, err = s.audioCost(ctx, v.ChildProjectID); err != nil {
				return Estimate{}, err
			}
			total := plan.Total()
			line.Planned, line.Shots, line.USD, line.Unknown, line.Unpriced = true, len(plan.Lines), total.USD+line.AudioUSD, total.Unknown, plan.Unpriced
			for _, l := range plan.Lines {
				line.Takes += l.Takes
			}
		}
		e.Lines = append(e.Lines, line)
		if !line.Included {
			continue
		}
		if has {
			shotNeed = max(shotNeed, plan.Overrun().ShotNeed)
			plans = append(plans, plan.Lines...)
		}
		included = append(included, line)
		e.Ready = e.Ready && line.Planned
		e.TotalUSD += line.USD
		e.Unknown = e.Unknown || line.Unknown
	}
	if budget.ProjectCeiling != nil {
		given, err := s.repo.Allocated(ctx, sourceID)
		if err != nil {
			return Estimate{}, err
		}
		available := max(*budget.ProjectCeiling-budget.ProjectSpent-given, 0)
		e.CeilingUSD, e.AvailableUSD = budget.ProjectCeiling, &available
		if e.TotalUSD > available+1e-9 {
			e.OverBudget = fmt.Sprintf("合計見積もり $%.2f が Project の予算上限の残り $%.2f を超えます。予算上限を上げるか、見積もりに含める案を減らしてください", e.TotalUSD, available)
		}
	}
	if e.OverBudget == "" && shotNeed > 0 {
		e.OverBudget = fmt.Sprintf("Shot の予算上限を超える Shot があります（必要額 $%.2f）。Shot の予算上限を上げるか、Quality Policy を下げてください", shotNeed)
	}
	if e.Ready && len(included) > 0 {
		raw, err := json.Marshal(struct {
			Lines []genplan.Line
			Of    []EstimateLine
		}{plans, included})
		if err != nil {
			return Estimate{}, err
		}
		sum := sha256.Sum256(raw)
		e.Token = hex.EncodeToString(sum[:16])
	}
	return e, nil
}

// audioCost approximates the paid audio of the video the planned Project will make.
func (s *Service) audioCost(ctx context.Context, projectID string) (float64, error) {
	if s.d.Audio == nil {
		return 0, nil
	}
	policy, err := s.policies.Get(ctx, projectID)
	if err != nil {
		return 0, err
	}
	script, err := s.plans.LatestScript(ctx, projectID)
	if err != nil {
		return 0, err
	}
	scenes, err := s.plans.ListScenes(ctx, projectID)
	if err != nil {
		return 0, err
	}
	video := audiosettings.Video{Quality: policy.Quality, Scenes: len(scenes)}
	for _, sc := range script.Doc.Script.Scenes {
		video.Lines = append(video.Lines, sc.Dialogue...)
	}
	for _, sc := range scenes {
		shots, err := s.plans.ListShots(ctx, sc.ID)
		if err != nil {
			return 0, err
		}
		for _, shot := range shots {
			video.Seconds += shot.Duration
		}
	}
	return s.d.Audio(ctx, projectID, video)
}
