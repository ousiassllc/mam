// Package draftplan picks the models and resolutions of the two stages of generation (Issue #1305): the draft stage lowers the resolution
// of the Quality Policy's assignment to the lowest one the model supports, and the promotion of a draft Take takes it back.
package draftplan

import (
	"fmt"
	"maps"
	"slices"
	"strconv"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
)

// Low is t at the lowest resolution its model supports below that of t; t itself when there is none. A model whose price is known keeps a
// known price: a resolution without one would be estimated as free.
func Low(cfg modeladapter.Config, t modeladapter.VideoTarget) modeladapter.VideoTarget {
	caps, ok := cfg.VideoCaps(t.Model)
	if !ok {
		return t
	}
	priced := cfg.VideoPerSecond(t) > 0
	low := t
	for _, r := range caps.Resolutions {
		c := modeladapter.VideoTarget{Model: t.Model, Resolution: r}
		if h := domain.ResolutionHeight(r); h > 0 && h < domain.ResolutionHeight(low.Resolution) && (!priced || cfg.VideoPerSecond(c) > 0) {
			low = c
		}
	}
	return low
}

// Config is cfg with the video routes of the Quality Policy lowered to the draft resolutions. forced is the Video Model the user fixed
// ("" when none): it is made at the lowest resolution below the policy's.
func Config(cfg modeladapter.Config, q domain.QualityPolicy, forced domain.ModelName) modeladapter.Config {
	pr, ok := cfg.Policies[q]
	if !ok {
		return cfg
	}
	if forced != "" {
		pr.Primary.Resolution = Low(cfg, modeladapter.VideoTarget{Model: forced, Resolution: pr.Primary.Resolution}).Resolution
	} else {
		pr.Primary, pr.Fallback = Low(cfg, pr.Primary), Low(cfg, pr.Fallback)
	}
	cfg.Policies = maps.Clone(cfg.Policies)
	cfg.Policies[q] = pr
	if candidates := cfg.Routing.Candidates[q]; len(candidates) > 0 {
		lowered := slices.Clone(candidates)
		for i := range lowered {
			lowered[i] = Low(cfg, lowered[i])
		}
		cfg.Routing.Candidates = maps.Clone(cfg.Routing.Candidates)
		cfg.Routing.Candidates[q] = lowered
	}
	return cfg
}

// Apply is Config for a Project that generates drafts (cfg and no mark otherwise), with the mark of the Takes it then makes.
func Apply(cfg modeladapter.Config, policy domain.ProjectPolicy, forced domain.ModelName) (modeladapter.Config, draft.Mark) {
	if !policy.Draft {
		return cfg, draft.Mark{}
	}
	return Config(cfg, policy.Quality, forced), draft.Mark{Stage: draft.StageDraft}
}

// Full is the model at the resolution a generation without drafts would make it under the Quality Policy: the policy's assignment or
// routing candidate of the model; for another model the primary's resolution, or the highest the model has below it.
func Full(cfg modeladapter.Config, q domain.QualityPolicy, m domain.ModelName) modeladapter.VideoTarget {
	pr := cfg.Policies[q]
	for _, t := range append([]modeladapter.VideoTarget{pr.Primary, pr.Fallback}, cfg.Routing.Candidates[q]...) {
		if t.Model == m {
			return t
		}
	}
	want := pr.Primary.Resolution
	t := modeladapter.VideoTarget{Model: m, Resolution: want}
	caps, ok := cfg.VideoCaps(m)
	if !ok || caps.SupportsResolution(want) || len(caps.Resolutions) == 0 {
		return t
	}
	t.Resolution = caps.Resolutions[0]
	for _, r := range caps.Resolutions {
		if h := domain.ResolutionHeight(r); h <= domain.ResolutionHeight(want) && h > domain.ResolutionHeight(t.Resolution) {
			t.Resolution = r
		}
	}
	return t
}

// USD writes the estimate of seconds of video of t ("不明" for a model whose price is not known; a model on this PC is free).
func USD(cfg modeladapter.Config, t modeladapter.VideoTarget, seconds float64) string {
	if _, _, local := cfg.LocalModel(t.Model); !local && cfg.VideoPerSecond(t) <= 0 {
		return "不明"
	}
	return "約 " + strconv.FormatFloat(cfg.VideoCost(t, seconds), 'f', 2, 64) + " USD"
}

// Notice is what the thread is told when a draft generation starts: what the drafts cost, and what making one of them again at the full
// resolution costs. low is the draft target, takes and seconds the clips of it.
func Notice(cfg modeladapter.Config, q domain.QualityPolicy, low modeladapter.VideoTarget, takes int, seconds float64) string {
	full := Full(cfg, q, low.Model)
	return fmt.Sprintf("ドラフト生成です。%s を %s で最大 %d 本作ります（見積り %s）。仕上げるのは選んだ Take だけです（%s で再生成する場合 1 本 %s。アップスケールは API 費用なし）。",
		low.Model, low.Resolution, takes, USD(cfg, low, seconds*float64(takes)), full.Resolution, USD(cfg, full, seconds))
}
