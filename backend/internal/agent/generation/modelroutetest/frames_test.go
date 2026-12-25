package modelroutetest_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/modelroute/routetest"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/modelreg"
	"github.com/ousiassllc/mam/backend/internal/frames"
	"github.com/ousiassllc/mam/backend/internal/repository"
)

// localFLF is a workflow of this PC that cannot run without a first and a last frame.
const localFLF domain.ModelName = "comfyui:bundled-comfyui/wan21-flf2v"

// newFrameRig is a rig whose BALANCED route is the FLF2V model with the image-to-video model as its alternative.
func newFrameRig(t *testing.T) *rig {
	t.Helper()
	config := func(cfg *modeladapter.Config) {
		cfg.LocalModels["bundled-comfyui/wan21-flf2v"] = localcfg.Model{
			Media: localcfg.MediaVideo, Workflow: &localcfg.Workflow{Assignments: []localcfg.Assignment{{Param: localcfg.ParamFirstFrame}, {Param: localcfg.ParamLastFrame}}},
			Video: &localcfg.VideoSettings{Durations: []float64{5}, Resolutions: []string{"720p"}},
		}
		cfg.Policies[domain.QualityBalanced] = modeladapter.PolicyRoute{
			Primary:  modeladapter.VideoTarget{Model: localFLF, Resolution: "720p"},
			Fallback: modeladapter.VideoTarget{Model: routetest.LocalVideo, Resolution: "720p"}, Takes: 1,
		}
	}
	publish := func(t *testing.T) {
		routetest.Publish(t)
		cfg := routetest.LocalConfig()
		config(&cfg)
		modeladapter.PublishLocal(cfg.Endpoints, cfg.LocalModels, cfg.Workflows)
		images, videos := domain.ImageModels(), domain.VideoModels()
		var is, vs []string
		for _, m := range images {
			if modelreg.RouteOf(string(m)) != modelreg.RouteAPI {
				is = append(is, string(m))
			}
		}
		for _, m := range videos {
			if modelreg.RouteOf(string(m)) != modelreg.RouteAPI {
				vs = append(vs, string(m))
			}
		}
		modelreg.Set(is, append(vs, string(localFLF)))
	}
	return newRigWith(t, publish, config, 1)
}

func (r *rig) makeFrame(t *testing.T, f frames.Frame) {
	t.Helper()
	job, err := r.orch.StartFrame(context.Background(), r.shotID, f)
	require.NoError(t, err)
	require.NoError(t, r.orch.Handle(context.Background(), job))
}

// lastFrameRecorded is what the Take and the prompt version of the only generation say about the end frame.
func (r *rig) lastFrameRecorded(t *testing.T) (take, request bool) {
	t.Helper()
	var params, output string
	require.NoError(t, r.db.Reader().QueryRow(`SELECT t.model_parameters, pv.model_adapter_output FROM take t JOIN prompt_version pv ON pv.id = t.prompt_version_id`).Scan(&params, &output))
	var lineage domain.TakeLineage
	require.NoError(t, json.Unmarshal([]byte(params), &lineage))
	var record struct {
		Requests map[domain.ModelName]struct {
			LastFrame bool `json:"last_frame"`
		} `json:"requests"`
	}
	require.NoError(t, json.Unmarshal([]byte(output), &record))
	for _, q := range record.Requests {
		request = request || q.LastFrame
	}
	return lineage.LastFrame, request
}

func TestFrames_AShotWithoutAnEndFrameNeverGoesToAFirstAndLastFrameModel(t *testing.T) {
	r := newFrameRig(t)
	require.NoError(t, r.runPack(t))

	require.NoError(t, r.runGenerate(t))

	_, videos := r.log.snapshot()
	assert.Equal(t, []domain.ModelName{routetest.LocalVideo}, videos)
	assert.NotNil(t, r.log.requests[0].FirstFrame)
	assert.Nil(t, r.log.requests[0].LastFrame)
	take, request := r.lastFrameRecorded(t)
	assert.False(t, take)
	assert.False(t, request)
}

func TestFrames_AnEndFrameIsGivenAsLastFrameAndRecorded(t *testing.T) {
	r := newFrameRig(t)
	require.NoError(t, r.runPack(t))
	before := r.shot(t).Shot.References()

	r.makeFrame(t, frames.End)

	refs := r.shot(t).Shot.References()
	end, ok := frames.Find(refs, frames.End)
	require.True(t, ok)
	assert.Equal(t, before, frames.Without(refs, frames.End), "the rest of the Pack stays")
	assert.Contains(t, r.chat.text(), "終了フレーム")

	require.NoError(t, r.runGenerate(t))

	_, videos := r.log.snapshot()
	require.Equal(t, []domain.ModelName{localFLF}, videos)
	req := r.log.requests[0]
	require.NotNil(t, req.FirstFrame)
	require.NotNil(t, req.LastFrame)
	assert.Empty(t, req.References, "the end frame is a frame, not a free reference")
	take, request := r.lastFrameRecorded(t)
	assert.True(t, take)
	assert.True(t, request)

	// A rebuild of the Pack makes the start frame again and keeps the end frame.
	require.NoError(t, r.runPack(t))
	kept, ok := frames.Find(r.shot(t).Shot.References(), frames.End)
	require.True(t, ok)
	assert.Equal(t, end.AssetID, kept.AssetID)
}

// Repair's "reference_rebuild" keeps the Shot's end frame: the one the pipeline made is made again from the new start frame.
func TestFrames_AReferenceRebuildMakesTheEndFrameAgain(t *testing.T) {
	r := newFrameRig(t)
	require.NoError(t, r.runPack(t))
	r.makeFrame(t, frames.End)
	require.NoError(t, r.runGenerate(t))
	old, ok := frames.Find(r.shot(t).Shot.References(), frames.End)
	require.True(t, ok)

	_, err := r.orch.Regenerate(context.Background(), r.shot(t), generation.Regeneration{Action: domain.RepairReferenceRebuild})
	require.NoError(t, err)

	end, ok := frames.Find(r.shot(t).Shot.References(), frames.End)
	require.True(t, ok)
	assert.NotEqual(t, old.AssetID, end.AssetID)
	assert.NotNil(t, r.log.requests[len(r.log.requests)-1].LastFrame)
}

func TestFrames_AFailOverToAModelWithoutALastFrameUsesTheFirstFrameOnly(t *testing.T) {
	r := newFrameRig(t)
	require.NoError(t, r.runPack(t))
	r.makeFrame(t, frames.End)
	r.log.refused = []domain.ModelName{localFLF}

	require.NoError(t, r.runGenerate(t))

	made := r.log.requests[len(r.log.requests)-1]
	_, videos := r.log.snapshot()
	assert.Equal(t, routetest.LocalVideo, videos[len(videos)-1])
	assert.NotNil(t, made.FirstFrame)
	assert.Nil(t, made.LastFrame)
	var params string
	require.NoError(t, r.db.Reader().QueryRow(`SELECT model_parameters FROM take`).Scan(&params))
	assert.NotContains(t, params, `"last_frame":true`)
}

func TestFrames_TheUsersFirstAndLastFrameModelIsRefusedWithoutAnEndFrame(t *testing.T) {
	r := newFrameRig(t)
	require.NoError(t, r.runPack(t))
	require.NoError(t, repository.NewLockRepository(r.db).SetShotLock(context.Background(), r.shotID, domain.ParamVideoModel, domain.LockManual, json.RawMessage(`"`+string(localFLF)+`"`)))

	_, err := r.orch.Start(context.Background(), r.shotID, "")

	require.ErrorContains(t, err, "最後のフレーム")
}

func TestFrames_NoStartFrameNoEndFrame(t *testing.T) {
	r := newFrameRig(t)

	_, err := r.orch.StartFrame(context.Background(), r.shotID, frames.End)

	require.ErrorContains(t, err, "no Keyframe")
}
