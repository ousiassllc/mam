package judge

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestAssetPath_StaysInsideTheAssetsDirectory(t *testing.T) {
	r := &Runner{Deps: Deps{AssetsDir: "/data/assets"}}
	p, err := r.assetPath("proj/a.mp4")
	assert.NoError(t, err)
	assert.Equal(t, "/data/assets/proj/a.mp4", p)
	for _, bad := range []string{"../etc/passwd", "proj/../../x", "/../x"} {
		_, err := r.assetPath(bad)
		assert.Error(t, err, bad)
	}
	_, err = (&Runner{}).assetPath("a")
	assert.Error(t, err, "no assets directory")
}

func TestSummary_SaysWhyTheNumbersAreMissing(t *testing.T) {
	res := domain.JudgeResult{Result: domain.JudgeFail, OverallConfidence: 0.9,
		Issues:  []domain.JudgeIssue{{Type: "face_identity_drift", Severity: domain.SeverityHigh, TimeRange: "1.0-2.0s", LockViolation: true}},
		Metrics: domain.JudgeMetrics{FaceIdentityStatus: domain.FaceUnavailable}}
	s := Summary("Scene 1 · Shot 2", "0123456789", res)
	assert.Contains(t, s, "Scene 1 · Shot 2 · Take 01234567")
	assert.Contains(t, s, "FAIL")
	assert.Contains(t, s, "[high] face_identity_drift 1.0-2.0s（LOCK 違反）")
	assert.Contains(t, s, "定性評価のみ")

	res.Metrics = domain.JudgeMetrics{FaceIdentityStatus: domain.FaceMeasured, FaceIdentity: []domain.FaceIdentityMetric{{Calibrated: true, Evaluated: false}}}
	s = Summary("Scene 1 · Shot 1", "x", res)
	assert.Contains(t, s, "顔を検出できないフレームが多い")
	assert.NotContains(t, s, "参照画像が足りず")

	res.Metrics = domain.JudgeMetrics{FaceIdentityStatus: domain.FaceMeasured, FaceIdentity: []domain.FaceIdentityMetric{{Calibrated: false, Evaluated: false}}}
	s = Summary("Scene 1 · Shot 1", "x", res)
	assert.Contains(t, s, "参照画像が足りず")
	assert.NotContains(t, s, "顔を検出できないフレームが多い")
}
