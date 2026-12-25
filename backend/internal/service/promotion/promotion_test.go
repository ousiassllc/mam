package promotion_test

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/enhancevideo"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/credential/credentialtest"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/promotion"
	"github.com/ousiassllc/mam/backend/internal/service/servicetest"
)

type planner struct{}

func (planner) Complete(context.Context, llm.Agent, llm.Request) (llm.Response, error) {
	return llm.Response{Text: `{"shot_objective":"A woman runs","duration":"4.0s","camera":{"framing":"medium"}}`, Provider: llm.ProviderAnthropic, Model: "fake"}, nil
}

// video records the resolutions asked for and the upscales run.
type video struct {
	mu          sync.Mutex
	resolutions []string
	scales      []float64
	file        []byte // what a video model answers
}

func (v *video) GenerateVideo(_ context.Context, _ string, req modeladapter.VideoRequest) (modeladapter.VideoResult, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.resolutions = append(v.resolutions, req.Resolution)
	return modeladapter.VideoResult{File: modeladapter.BlobOf(v.file), MimeType: "video/mp4"}, nil
}

func (v *video) EnhanceVideo(_ context.Context, req enhancevideo.Request) (modeladapter.VideoResult, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.scales = append(v.scales, req.Scale)
	return modeladapter.VideoResult{File: modeladapter.BlobOf([]byte("larger")), MimeType: "video/mp4"}, nil
}

func (v *video) asked() []string {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]string(nil), v.resolutions...)
}

type app struct {
	svc           *service.Services
	video         *video
	project, shot string
}

func newApp(t *testing.T, withUpscaler bool, options ...func(*service.Deps)) app {
	t.Helper()
	db := testdb.Open(t)
	v := &video{file: []byte("video")}
	cfg := modeladapter.DefaultConfig()
	cfg.Routing.Enabled = false
	backends := modeladapter.Backends{Video: map[domain.ModelName]modeladapter.VideoBackend{domain.ModelSeedance2: v, domain.ModelKling3: v}}
	if withUpscaler {
		tpl, ok := localcfg.TemplateByID("video-upscale-seedvr2-3b")
		require.True(t, ok)
		cfg.Endpoints = map[string]localcfg.Endpoint{"box": {Kind: localcfg.KindComfyUI, BaseURL: "http://127.0.0.1:1"}}
		cfg.LocalModels = map[string]localcfg.Model{localcfg.Key("box", "seedvr2"): tpl.Model}
		backends.Video[domain.ModelName(localcfg.ID(localcfg.KindComfyUI, "box", "seedvr2"))] = v
	}
	jobs := jobqueue.New(repository.NewJobRepository(db), jobqueue.Options{})
	deps := service.Deps{
		DB: db, Credentials: credentialtest.New(), AssetsDir: filepath.Join(t.TempDir(), "assets"), LLM: planner{}, Jobs: jobs,
		Models: modeladapter.New(cfg, backends),
	}
	for _, o := range options {
		o(&deps)
	}
	svc := servicetest.New(t, deps)
	ctx, cancel := context.WithCancel(context.Background())
	jobs.Start(ctx)
	t.Cleanup(func() { cancel(); jobs.Stop() })

	p, err := svc.Projects.Create(context.Background(), service.CreateProjectInput{Content: "美容液のCMを作りたい"})
	require.NoError(t, err)
	scene, err := svc.Plans.CreateScene(context.Background(), p.ID, service.SceneForm{Title: "Street"})
	require.NoError(t, err)
	withShot, err := svc.Plans.CreateShot(context.Background(), scene.Scene.ID, service.ShotForm{Objective: "走り出す", DurationSeconds: "4"})
	require.NoError(t, err)
	return app{svc: svc, video: v, project: p.ID, shot: withShot.Shots[0].ID}
}

// generate makes the Takes of the Shot and waits until it is idle with them.
func (a app) generate(t *testing.T) draft.ShotTakes {
	t.Helper()
	_, err := a.svc.Generation.GenerateShot(context.Background(), a.shot, "")
	require.NoError(t, err)
	return a.idle(t, 1)
}

func (a app) idle(t *testing.T, takes int) draft.ShotTakes {
	t.Helper()
	var out draft.ShotTakes
	require.Eventually(t, func() bool {
		frag, err := a.svc.Generation.Shot(context.Background(), a.shot)
		if err != nil || frag.State.Busy() {
			return false
		}
		out, err = a.svc.Drafts.Shot(context.Background(), a.shot)
		return err == nil && len(out.Takes) >= takes
	}, 10*time.Second, 10*time.Millisecond)
	return out
}

func TestWithoutDraftsGenerationIsUnchanged(t *testing.T) {
	a := newApp(t, false)
	shot := a.generate(t)

	assert.False(t, shot.Enabled)
	assert.False(t, shot.HasDrafts)
	assert.Empty(t, shot.Takes[0].Stage)
	assert.Nil(t, shot.Takes[0].Regenerate)
	assert.Equal(t, "720p", shot.Takes[0].Resolution)
	_, err := a.svc.Drafts.Promote(context.Background(), promotion.Request{TakeID: shot.Takes[0].ID, Method: draft.MethodRegenerate})
	assertCode(t, apperr.CodeInvalidInput, err)
}

func TestDraftTakesAreLowResolutionAndOnlyTheChosenOneIsRegenerated(t *testing.T) {
	a := newApp(t, false)
	ctx := context.Background()
	setting, err := a.svc.Drafts.SetEnabled(ctx, a.project, true)
	require.NoError(t, err)
	require.NotNil(t, setting.Estimate)
	assert.Equal(t, "480p", setting.Estimate.Draft.Resolution)
	assert.Equal(t, "720p", setting.Estimate.Full.Resolution)
	assert.NotEqual(t, setting.Estimate.Draft.Cost, setting.Estimate.Full.Cost)

	shot := a.generate(t)
	require.True(t, shot.HasDrafts)
	drafts := len(shot.Takes)
	for _, take := range shot.Takes {
		assert.Equal(t, "draft", take.Stage)
		assert.Equal(t, "480p", take.Resolution)
	}
	chosen := shot.Takes[0]
	require.NotNil(t, chosen.Regenerate)
	assert.True(t, chosen.Regenerate.Available)
	assert.Equal(t, "720p", chosen.Regenerate.Resolution)
	assert.Contains(t, chosen.Regenerate.Cost, "USD")
	assert.False(t, chosen.Upscale.Available, "no upscaler is installed")
	_, err = a.svc.Drafts.Promote(ctx, promotion.Request{TakeID: chosen.ID, Method: draft.MethodUpscale})
	assertCode(t, apperr.CodeUnavailable, err)

	_, err = a.svc.Drafts.Promote(ctx, promotion.Request{TakeID: chosen.ID, Method: draft.MethodRegenerate})
	require.NoError(t, err)
	after := a.idle(t, drafts+1)

	require.Len(t, after.Takes, drafts+1, "one Take per promotion")
	final := after.Takes[drafts]
	assert.Equal(t, "final", final.Stage)
	assert.Equal(t, chosen.ID, final.PromotedFromID)
	assert.Equal(t, chosen.Label, final.PromotedFrom)
	assert.Equal(t, "720p", final.Resolution)
	assert.Equal(t, chosen.ModelName, final.ModelName)
	assert.True(t, final.Selected, "the promoted Take replaces its draft")
	require.Eventually(t, func() bool {
		thread, err := a.svc.Chat.Messages(ctx, a.project, "")
		return err == nil && slices.ContainsFunc(thread.Messages, func(m domain.ThreadMessage) bool {
			return strings.Contains(m.Content, "Rough Cut を作り直してください")
		})
	}, 10*time.Second, 10*time.Millisecond, "an Edit Timeline made before still plays the draft")
	asked := a.video.asked()
	assert.Equal(t, "720p", asked[len(asked)-1])
	assert.Len(t, asked, drafts+1)
}

func TestADraftTakeIsUpscaledByTheLocalWorkflow(t *testing.T) {
	a := newApp(t, true)
	ctx := context.Background()
	_, err := a.svc.Drafts.SetEnabled(ctx, a.project, true)
	require.NoError(t, err)
	shot := a.generate(t)
	chosen := shot.Takes[0]
	require.True(t, chosen.Upscale.Available, chosen.Upscale.Reason)
	assert.False(t, chosen.Interpolate.Available, "no RIFE workflow")

	_, err = a.svc.Drafts.Promote(ctx, promotion.Request{TakeID: chosen.ID, Method: draft.MethodUpscale, Interpolate: true})
	assertCode(t, apperr.CodeUnavailable, err)
	// No Take named: the draft the Shot uses, else the best of the drafts; here the user's choice.
	_, err = a.svc.Takes.Select(ctx, chosen.ID)
	require.NoError(t, err)
	_, err = a.svc.Drafts.Promote(ctx, promotion.Request{ShotID: a.shot, Method: draft.MethodUpscale})
	require.NoError(t, err)
	after := a.idle(t, len(shot.Takes)+1)

	final := after.Takes[len(after.Takes)-1]
	assert.Equal(t, "final", final.Stage)
	assert.Equal(t, chosen.ID, final.PromotedFromID)
	assert.Equal(t, "アップスケール", final.Method)
	assert.Equal(t, "720p", final.Resolution)
	assert.True(t, final.Selected)
	assert.Len(t, a.video.asked(), len(shot.Takes), "no video model is called for an upscale")
	require.Len(t, a.video.scales, 1)
	assert.InDelta(t, 1.5, a.video.scales[0], 1e-9, "480p to 720p")
}

func assertCode(t *testing.T, want apperr.Code, err error) {
	t.Helper()
	e, ok := apperr.As(err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, want, e.Code, err.Error())
}
