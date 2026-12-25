// Package localbackends builds the backends of the whole setting: the built-in vendors (modeladapter.NewBackends)
// and a backend for every model defined on a registered endpoint (spec/architecture/local-models.md §2). The
// settings service calls it again whenever the user saves an endpoint or a model, and the result goes to
// modeladapter.Adapter.Reload.
package localbackends

import (
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/chatgptid"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/comfyui"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localhttp"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/openaicompat"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/providerbackends"
	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/modelreg"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
)

// Options of Build.
type Options struct {
	// PollEvery is the wait between two status requests of a running ComfyUI job (0: 2 seconds).
	PollEvery time.Duration
	// StagingDir is where downloaded videos are staged until the caller stores them.
	StagingDir string
	// Vendor are the options of the built-in vendors' backends.
	Vendor []modeladapter.BackendOption
	// ChatGPTImage is the backend of the chatgptid models (image generation with a ChatGPT subscription); nil leaves
	// the model without a backend. It is offered for selection (Publish) only while ChatGPTImageEnabled is true.
	ChatGPTImage        modeladapter.ImageBackend
	ChatGPTImageEnabled func() bool
	// Prepare, when set, runs before every call of a model of a registered endpoint (the bundled ComfyUI is
	// started here when it is not running). A failure is the failure of the call.
	Prepare PrepareFunc
	// Unresponsive, when set, is told that the ComfyUI of an endpoint stopped answering (localcfg.UnresponsiveError). It
	// MUST NOT block.
	Unresponsive func(endpoint string)
	// Hold, when set, keeps the GPU from the next job while a cancelled one of an endpoint of this PC may still run.
	Hold func() *gpugate.Hold
}

// Build returns the backends of cfg. A model of an endpoint that cannot be built (a bad base URL) is
// left out, so the model has no backend and the Adapter routes around it; configcheck refuses such a
// setting before it is saved.
func Build(cfg modeladapter.Config, keys credential.Store, o Options) modeladapter.Backends {
	vendorOpts := append([]modeladapter.BackendOption{modeladapter.WithStagingDir(o.StagingDir)}, o.Vendor...)
	// One set of HTTP clients (one connection pool each) serves the built-in vendors and the providers.
	apis := modeladapter.APIs(cfg, keys, nil, o.PollEvery, vendorOpts...)
	b := modeladapter.BackendsOf(cfg, apis)
	// The models the provider setting sends to OpenRouter, fal.ai or Replicate are called through it (spec/architecture/model-adapters.md §9.6).
	providerbackends.Install(b.Video, cfg, apis)
	if o.ChatGPTImage != nil {
		for _, e := range chatgptid.Entries() {
			b.Image[e.Model] = o.ChatGPTImage
		}
	}
	clients := map[string]*localhttp.Client{}
	for name, e := range cfg.Endpoints {
		c, err := localhttp.New(name, e, keys, o.StagingDir)
		if err != nil {
			continue
		}
		c.PollEvery = o.PollEvery
		if o.Unresponsive != nil {
			c.OnUnresponsive = func() { o.Unresponsive(name) }
		}
		if localcfg.OnThisGPU(e.BaseURL) {
			c.Hold = o.Hold
		}
		clients[name] = c
	}
	for key, m := range cfg.LocalModels {
		endpoint, name, ok := localcfg.SplitKey(key)
		client := clients[endpoint]
		if !ok || client == nil {
			continue
		}
		id := domain.ModelName(localcfg.ID(cfg.Endpoints[endpoint].Kind, endpoint, name))
		switch cfg.Endpoints[endpoint].Kind {
		case localcfg.KindComfyUI:
			backend := &comfyui.Backend{Client: client, Model: m}
			if m.Media == localcfg.MediaVideo {
				b.Video[id] = wrapVideo(endpoint, o.Prepare, backend)
			} else {
				b.Image[id] = wrapImage(endpoint, o.Prepare, backend)
			}
		case localcfg.KindOpenAICompat:
			if m.Media == localcfg.MediaImage {
				b.Image[id] = wrapImage(endpoint, o.Prepare, openaicompat.Backend{Client: client, CostPerImage: m.CostPerImage})
			}
		}
	}
	for id, w := range cfg.Workflows {
		if client := clients[w.Endpoint]; client != nil && cfg.Endpoints[w.Endpoint].Kind == localcfg.KindComfyUI {
			buildSaved(b, domain.ModelName(id), w, client, o.Prepare)
		}
	}
	return b
}

// Publish makes the models of cfg selectable everywhere a model name is validated (modelreg, read by
// domain.ImageModels and domain.VideoModels): the locks of a Shot, the Director's commands, the settings
// screen. Call it whenever the backends are rebuilt. The ChatGPT subscription's image models are listed only
// while the user has turned it on, so they are never offered while they would not be called.
func (o Options) Publish(cfg modeladapter.Config) {
	modeladapter.PublishLocal(cfg.Endpoints, cfg.LocalModels, cfg.Workflows)
	images := localcfg.IDs(cfg.Endpoints, cfg.LocalModels, localcfg.MediaImage)
	savedImages, savedVideos, labels := savedLists(cfg.Workflows)
	images = append(images, savedImages...)
	on := o.ChatGPTImage != nil && o.ChatGPTImageEnabled != nil && o.ChatGPTImageEnabled()
	for _, e := range chatgptid.Entries() {
		if on {
			images = append(images, string(e.Model))
		}
		// The label is published whether or not the model is on: the batches made while it was on still name it.
		labels[string(e.Model)] = e.Label
	}
	modelreg.Set(images, append(localcfg.IDs(cfg.Endpoints, cfg.LocalModels, localcfg.MediaVideo), savedVideos...))
	modelreg.SetLabels(labels)
}

// Publish is Options.Publish without the ChatGPT image model.
func Publish(cfg modeladapter.Config) { Options{}.Publish(cfg) }
