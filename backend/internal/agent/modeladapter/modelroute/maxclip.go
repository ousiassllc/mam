package modelroute

import (
	"context"
	"slices"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

// LongestClip is the longest clip a Shot of the Quality Policy can be generated as: the longer of its primary and alternative video
// model, since a Shot that only the alternative holds is given to it. A model that cannot be used now does not count while the other one can
// (when neither can, the start is refused and the assignment's lengths stand). 0 means no limit is known (no route, no lengths, or a model
// whose clip is as long as its sound).
func (e Env) LongestClip(q domain.QualityPolicy) float64 {
	route, ok := e.Config.Policies[q]
	if !ok {
		return 0
	}
	models := pairOf(route.Primary.Model, route.Fallback.Model)
	if usable := slices.DeleteFunc(slices.Clone(models), func(m domain.ModelName) bool { return !e.check(m).Available }); len(usable) > 0 {
		models = usable
	}
	longest := 0.0
	for _, m := range models {
		caps, ok := e.Config.VideoCaps(m)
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
	return func(ctx context.Context, projectID string) (float64, error) {
		policy, err := policies.Get(ctx, projectID)
		if err != nil {
			return 0, err
		}
		env := ForAdapter(a).Memoised()
		return env.WithConfig(env.Effective()).LongestClip(policy.Quality), nil
	}
}
