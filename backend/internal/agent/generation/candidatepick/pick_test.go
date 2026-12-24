package candidatepick

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

func verdict(result domain.JudgeVerdict, confidence float64, issues ...domain.JudgeIssue) *domain.JudgeResult {
	return &domain.JudgeResult{Result: result, OverallConfidence: confidence, Issues: issues}
}

func issue(severity domain.IssueSeverity) domain.JudgeIssue {
	return domain.JudgeIssue{Severity: severity, Dimension: domain.DimProductAccuracy}
}

func TestBestTake_APassingTakeBeatsAFailingOneWhateverTheConfidence(t *testing.T) {
	all := []Judged{{Number: 1, Result: verdict(domain.JudgeFail, 0.99)}, {Number: 2, Result: verdict(domain.JudgePass, 0.6)}}
	best, ok := Best(all, nil)
	require.True(t, ok)
	assert.Equal(t, 2, best.Number)
}

func TestBestTake_AmongEqualVerdictsTheHigherTakeScoreThenTheEarlierTakeWins(t *testing.T) {
	cases := map[string]struct {
		all  []Judged
		want int
	}{
		"fewer severe issues": {[]Judged{
			{Number: 1, Result: verdict(domain.JudgeFail, 0.9, issue(domain.SeverityHigh))},
			{Number: 2, Result: verdict(domain.JudgeFail, 0.5, issue(domain.SeverityLow))},
		}, 2},
		"the confidence does not rank Takes": {[]Judged{
			{Number: 1, Result: verdict(domain.JudgePass, 0.7)},
			{Number: 2, Result: verdict(domain.JudgePass, 0.9)},
		}, 1},
		"a full tie keeps the earlier take": {[]Judged{
			{Number: 3, Result: verdict(domain.JudgePass, 0.8)},
			{Number: 2, Result: verdict(domain.JudgePass, 0.8)},
		}, 2},
	}
	for name, tc := range cases {
		best, ok := Best(tc.all, nil)
		require.True(t, ok, name)
		assert.Equal(t, tc.want, best.Number, name)
	}
}

// The Judge picks the AI Pick (and in AUTO MODE the Selected Take) with domain.PickTake: the Best
// Take of a Candidate run must be the same Take, or the Shot's Take and its adopted Spec part ways.
func TestBestTake_ChoosesTheTakeDomainPickTakeChooses(t *testing.T) {
	cases := map[string][]Judged{
		"two passing Takes, the later more confident": {
			{Number: 1, Result: verdict(domain.JudgePass, 0.6)},
			{Number: 2, Result: verdict(domain.JudgePass, 0.9)},
		},
		"two passing Takes, the later one with the lighter issue": {
			{Number: 1, Result: verdict(domain.JudgePass, 0.9, issue(domain.SeverityMedium))},
			{Number: 2, Result: verdict(domain.JudgePass, 0.5, issue(domain.SeverityLow))},
		},
		"a pass beats a more confident fail": {
			{Number: 1, Result: verdict(domain.JudgeFail, 0.99)},
			{Number: 2, Result: verdict(domain.JudgePass, 0.1, issue(domain.SeverityMedium))},
		},
	}
	for name, all := range cases {
		var takes []domain.TakeInfo
		for _, j := range all {
			scores := domain.ScoreTake(j.Result.Issues)
			takes = append(takes, domain.TakeInfo{Take: domain.Take{ID: fmt.Sprint(j.Number)}, Scores: &scores, Verdict: j.Result.Result})
		}
		want, _, ok := domain.PickTake(takes)
		require.True(t, ok, name)
		best, ok := Best(all, nil)
		require.True(t, ok, name)
		assert.Equal(t, want, fmt.Sprint(best.Number), name)
	}
}

// A pass whose scores are under the Minimum acceptance score is not accepted by the Retry Policy, so
// PickBest never selects it while some other Take is accepted: the Best Take must not be it either.
func TestBestTake_PrefersTheTakesTheRetryPolicyAcceptsLikePickBest(t *testing.T) {
	template := domain.TemplateProductCM
	eff := domain.ProjectPolicy{Quality: domain.QualityBalanced, Template: template}.Effective()
	weak := verdict(domain.JudgePass, 0.9) // no Issue: the best Take score, but the Judge scored it low
	weak.Scores = map[domain.EvaluationAxis]float64{}
	strong := verdict(domain.JudgePass, 0.9, issue(domain.SeverityLow)) // a minor Issue: a lower Take score
	strong.Scores = map[domain.EvaluationAxis]float64{}
	for _, a := range template.Axes() {
		weak.Scores[a], strong.Scores[a] = 1, 100
	}
	require.False(t, weak.Accepted(eff, template))
	require.True(t, strong.Accepted(eff, template))
	accepted := func(res domain.JudgeResult) bool { return res.Accepted(eff, template) }

	best, ok := Best([]Judged{{Number: 1, Result: weak}, {Number: 2, Result: strong}}, accepted)
	require.True(t, ok)
	assert.Equal(t, 2, best.Number, "the accepted Take wins although the other scores higher by its Issues")

	best, ok = Best([]Judged{{Number: 1, Result: weak}, {Number: 2, Result: verdict(domain.JudgeFail, 0.9)}}, accepted)
	require.True(t, ok)
	assert.Equal(t, 1, best.Number, "when none is accepted the best of all stands")
}

func TestBestTake_ATakeThatCouldNotBeJudgedIsNeverPreferredAndNoneJudgedMeansNoPick(t *testing.T) {
	best, ok := Best([]Judged{{Number: 1}, {Number: 2, Result: verdict(domain.JudgeFail, 0.1, issue(domain.SeverityHigh))}}, nil)
	require.True(t, ok)
	assert.Equal(t, 2, best.Number, "even a bad verdict beats no verdict")

	_, ok = Best([]Judged{{Number: 1}, {Number: 2}}, nil)
	assert.False(t, ok)
}

func TestSevere_OnlyAFailWithAHighSeverityIssueOrALockViolationIsSevere(t *testing.T) {
	assert.True(t, Severe(*verdict(domain.JudgeFail, 0.5, issue(domain.SeverityHigh))))
	assert.True(t, Severe(*verdict(domain.JudgeFail, 0.5, domain.JudgeIssue{Severity: domain.SeverityMedium, LockViolation: true})))
	assert.False(t, Severe(*verdict(domain.JudgeFail, 0.5, issue(domain.SeverityMedium), issue(domain.SeverityLow))))
	assert.False(t, Severe(*verdict(domain.JudgeFail, 0.5)))
	assert.False(t, Severe(*verdict(domain.JudgePass, 0.9, issue(domain.SeverityHigh))), "the Judge decides pass and fail; a pass is never retaken")
}
