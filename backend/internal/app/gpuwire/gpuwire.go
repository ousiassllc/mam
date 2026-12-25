// Package gpuwire connects this PC's GPU arbitration to the local LLM, the local backends and the bundled ComfyUI
// (spec/architecture/local-models.md §4.12, §4.13; local-llm.md §10.3).
package gpuwire

import (
	"context"
	"errors"
	"log/slog"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localbackends"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/proc"
	"github.com/ousiassllc/mam/backend/internal/service/llmlocal"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
)

// LLM is the local LLM that gives the GPU back. *llmlocal.Service implements it.
type LLM interface {
	BeforeGeneration(ctx context.Context) error
}

// Deps are what the hooks work with. Manager and Models are asked at every use: both are made after the backends.
type Deps struct {
	LLM     *llmlocal.Service
	Manager func() *modelmanager.Service
	Models  func() *modeladapter.Adapter
	Logger  *slog.Logger
}

// Wire sets the hooks of the local backends and returns what has the local LLM give the GPU back before a generation on an
// endpoint (the runs of saved workflows use it too).
func Wire(d Deps, o *localbackends.Options) (release func(ctx context.Context, endpoint string) error) {
	d.LLM.SetGate(gpugate.Default)
	release = Release(d.LLM, func(endpoint string) string { return d.Models().Config().Endpoints[endpoint].BaseURL }, d.Logger)
	o.Prepare = func(ctx context.Context, endpoint string) error {
		if err := release(ctx, endpoint); err != nil {
			return err
		}
		if m := d.Manager(); m != nil {
			return m.Prepare(ctx, endpoint)
		}
		return nil
	}
	o.Hold = gpugate.Default.Hold
	o.Unresponsive = func(endpoint string) {
		if m := d.Manager(); m != nil && endpoint == modelmanager.BundledEndpoint {
			restart(m, d.Logger)
		}
	}
	return release
}

// Release makes the local LLM give the GPU back before a generation on an endpoint of this PC (baseURL gives its address). A
// generation on another PC leaves it alone: it does not use this GPU, and a call of the LLM may be running. A server of mam
// that stays on the GPU stops the generation before it starts; every other failure only costs memory.
func Release(llm LLM, baseURL func(endpoint string) string, logger *slog.Logger) func(context.Context, string) error {
	return func(ctx context.Context, endpoint string) error {
		if !localcfg.OnThisGPU(baseURL(endpoint)) {
			return nil
		}
		err := llm.BeforeGeneration(ctx)
		if err == nil {
			return nil
		}
		var held *gpugate.ReleaseError
		if errors.As(err, &held) {
			return err
		}
		logger.Warn("unloading the local LLM failed; generating anyway", "err", err)
		return nil
	}
}

// restart restarts the bundled engine (stop, start, GET /system_stats), holding the GPU's turns back meanwhile.
func restart(m *modelmanager.Service, logger *slog.Logger) {
	m.Recovery.Run(logger, func() bool { return m.Engine().Process.State == proc.StateRunning }, gpugate.Default.Block, func() error {
		if err := m.StopEngine(); err != nil {
			return err
		}
		_, err := m.StartEngine(context.Background())
		return err
	})
}
