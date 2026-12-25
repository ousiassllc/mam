// Package lastframetest tests which requests of Prepare carry the last frame of a job (Issue #1303).
package lastframetest

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
)

func TestPrepare_LastFrame(t *testing.T) {
	in := &modeladapter.Input{Data: []byte("png"), MimeType: "image/png"}
	job := modeladapter.VideoJob{DurationSeconds: 5, FirstFrame: in, LastFrame: in, References: []modeladapter.Input{*in}}
	prefer := job
	prefer.PreferReferences = true
	for name, tc := range map[string]struct {
		model       domain.ModelName
		job         modeladapter.VideoJob
		first, last bool
	}{
		"a model that takes a last frame":                   {domain.ModelKling3, job, true, true},
		"a model that takes only a first frame":             {domain.ModelRunwayGen45, job, true, false},
		"references are preferred by a model that has them": {domain.ModelSeedance2, prefer, false, false},
		"references are preferred by a frames only model":   {domain.ModelKling3, prefer, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			req, err := modeladapter.Prepare(modeladapter.VideoTarget{Model: tc.model, Resolution: "720p"}, tc.job)
			require.NoError(t, err)
			assert.Equal(t, tc.first, req.FirstFrame != nil, "first frame")
			assert.Equal(t, tc.last, req.LastFrame != nil, "last frame")
		})
	}
}
