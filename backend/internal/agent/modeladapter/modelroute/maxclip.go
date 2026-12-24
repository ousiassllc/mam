package modelroute

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// LongestClip is the longest clip a Shot of the Quality Policy can be generated as: the longer of its primary and alternative video
// model, since a Shot that only the alternative holds is given to it. 0 means no limit is known (no route, no lengths, or a model whose
// clip is as long as its sound).
func LongestClip(cfg modeladapter.Config, q domain.QualityPolicy) float64 {
	route, ok := cfg.Policies[q]
	if !ok {
		return 0
	}
	longest := 0.0
	for _, m := range []domain.ModelName{route.Primary.Model, route.Fallback.Model} {
		caps, ok := cfg.VideoCaps(m)
		if !ok || len(caps.Durations) == 0 {
			continue
		}
		if caps.AudioLength {
			return 0
		}
		longest = max(longest, caps.Durations[len(caps.Durations)-1])
	}
	return longest
}

// PolicyReader reads the Quality/Cost Policy of a Project (*repository.PolicyRepository).
type PolicyReader interface {
	Get(ctx context.Context, projectID string) (domain.ProjectPolicy, error)
}

// MaxClip is LongestClip of the assignment a generation of the Project would use now. It is nil without a Model Adapter.
func MaxClip(a *modeladapter.Adapter, policies PolicyReader) func(ctx context.Context, projectID string) (float64, error) {
	if a == nil {
		return nil
	}
	effective := Effective(a)
	return func(ctx context.Context, projectID string) (float64, error) {
		policy, err := policies.Get(ctx, projectID)
		if err != nil {
			return 0, err
		}
		return LongestClip(effective(), policy.Quality), nil
	}
}
