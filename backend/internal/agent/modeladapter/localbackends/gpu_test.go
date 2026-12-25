package localbackends_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyuitest"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/gpucall"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localbackends"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/progress"
	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/apperr/errmap"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

// twoEndpoints is an Adapter over two endpoints of this PC with a high max_concurrency, behind a GPU gate of one.
func twoEndpoints(t *testing.T, a, b localcfg.Endpoint) *modeladapter.Adapter {
	t.Helper()
	tpl, ok := localcfg.TemplateByID("txt2img-sdxl")
	require.True(t, ok)
	cfg := modeladapter.DefaultConfig()
	cfg.Endpoints = map[string]localcfg.Endpoint{"a": a, "b": b}
	cfg.LocalModels = map[string]localcfg.Model{"a/m": tpl.Model, "b/m": tpl.Model}
	o := localbackends.Options{PollEvery: 10 * time.Millisecond, StagingDir: t.TempDir()}
	ad := modeladapter.New(cfg, localbackends.Build(cfg, nil, o))
	ad.GPU = gpugate.New(1)
	return ad
}

func generate(ctx context.Context, a *modeladapter.Adapter, endpoint string, waiting chan<- struct{}) error {
	ctx = progress.With(ctx, func(u progress.Update) {
		if u.Waiting {
			waiting <- struct{}{}
		}
	})
	target := modeladapter.ImageTarget{Model: domain.ModelName(localcfg.ID(localcfg.KindComfyUI, endpoint, "m"))}
	_, err := a.GenerateImageVia(ctx, modeladapter.ImageRoute{Primary: target, Fallback: target}, modeladapter.PurposeNewReference,
		modeladapter.ImageRequest{Prompt: "x"})
	return err
}

// Calls of different endpoints of this PC, and a run that does not go through the Adapter, take turns on the GPU.
func TestCallsOfThisPCRunOneAtATime(t *testing.T) {
	f := comfyuitest.New(t)
	f.Hold = make(chan struct{})
	e := localcfg.Endpoint{Kind: localcfg.KindComfyUI, BaseURL: f.URL(), MaxConcurrency: 4}
	a := twoEndpoints(t, e, e)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	waiting := make(chan struct{}, 16)
	errs := make(chan error, 3)
	go func() { errs <- generate(ctx, a, "a", waiting) }()
	require.Eventually(t, func() bool { return len(f.Submitted()) == 1 }, 10*time.Second, time.Millisecond)
	for _, endpoint := range []string{"a", "b"} {
		go func() { errs <- generate(ctx, a, endpoint, waiting) }()
		<-waiting
	}
	ran := make(chan struct{})
	go func() {
		release, err := gpucall.Slot(progress.With(ctx, func(u progress.Update) {
			if u.Waiting {
				waiting <- struct{}{}
			}
		}), a.GPU, "a", e.BaseURL)
		if err == nil {
			release()
		}
		close(ran)
	}()
	<-waiting

	assert.Len(t, f.Submitted(), 1, "nothing else reaches ComfyUI while one job runs")
	select {
	case <-ran:
		t.Fatal("the run of a workflow got the GPU while a job runs")
	default:
	}
	close(f.Hold)
	for range 3 {
		require.NoError(t, <-errs)
	}
	<-ran
}

// A call that waits behind a job of a silent server goes on once that job is given up.
func TestASilentServerDoesNotKeepTheOthersWaiting(t *testing.T) {
	hung, fine := comfyuitest.New(t), comfyuitest.New(t)
	hung.Hold, hung.MuteAfterPrompt = make(chan struct{}), true
	t.Cleanup(func() { close(hung.Hold) })
	a := twoEndpoints(t,
		localcfg.Endpoint{Kind: localcfg.KindComfyUI, BaseURL: hung.URL(), UnresponsiveSeconds: 1},
		localcfg.Endpoint{Kind: localcfg.KindComfyUI, BaseURL: fine.URL()})
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	waiting := make(chan struct{}, 4)
	first := make(chan error, 1)
	go func() { first <- generate(ctx, a, "a", waiting) }()
	require.Eventually(t, func() bool { return len(hung.Submitted()) == 1 }, 10*time.Second, time.Millisecond)

	require.NoError(t, generate(ctx, a, "b", waiting))

	assert.Equal(t, apperr.CodeUnresponsive, errmap.Explain(<-first).Code, "the reason get_job and the chat show")
}
