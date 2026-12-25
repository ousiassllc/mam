// Package modelmanager is the model manager of the settings screen and of the MCP tools: the bundled ComfyUI
// engine (download, start, stop), the catalog of local image and video models (install, delete, licenses) and the
// read-only view of an external ComfyUI (spec/architecture/model-manager/model-manager.md, "Service API"). The trial
// generation outside any Project is a batch of the generation test service (package gentest).
//
// The engine and the models are below one directory: next to mam.exe on Windows, so that the uninstaller removes them with the
// application, and in the data directory on macOS, outside MAM.app (which the auto-update replaces as a whole). An installed model appears as a model of the managed endpoint "bundled-comfyui" (localmodels) and
// is then selectable everywhere a #831 model is. Downloads are background jobs (domain.JobModelInstall, resumable):
// Register installs the handler, JobStatus reads the progress.
//
// Like localmodels it does not import package service: its refusals are the Err values below and *InvalidError.
package modelmanager

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localbackends"
	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/detect"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/engine"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/extract"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/fetch"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/gpu"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/hf"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/nodes"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/proc"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/store"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/track"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/localmodels"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/civitai"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/instlog"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/loraimport"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/mmlicense"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/recovery"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/vramcache"
	"github.com/ousiassllc/mam/backend/internal/service/modelsettings"
)

// BundledEndpoint is the endpoint (kind comfyui) of the bundled engine: the engine's address, and the models that
// are installed. Its models are "comfyui:bundled-comfyui/<name>".
const BundledEndpoint = "bundled-comfyui"

// HuggingFaceProvider is the credential.Store provider of the optional Hugging Face token.
const HuggingFaceProvider = "huggingface"

// Errors of the service. A refusal that the user can fix is an *InvalidError (the message is shown).
var (
	// ErrUnsupported: the bundled engine exists on Windows and on macOS (Apple silicon, macOS 14 or later) only; elsewhere use an external ComfyUI.
	ErrUnsupported = errors.New("modelmanager: the bundled engine is available on Windows and Apple silicon macOS only")
	// ErrNotFound: no such model, job or trial.
	ErrNotFound = errors.New("modelmanager: not found")
	// ErrEngineNotInstalled: the engine is not installed (a model needs it).
	ErrEngineNotInstalled = errors.New("modelmanager: the engine is not installed")
	// ErrAlreadyInstalled: the model is installed. ErrNotInstalled: it is not.
	ErrAlreadyInstalled = errors.New("modelmanager: already installed")
	ErrNotInstalled     = errors.New("modelmanager: not installed")
	// ErrConsentRequired: the license of the model has to be accepted first.
	ErrConsentRequired = errors.New("modelmanager: the license has to be accepted before the install")
	// ErrBusy: an install of the model is running.
	ErrBusy = errors.New("modelmanager: an install is running")
	// ErrNoGPU: no supported GPU was found and the CPU was not chosen; use an external ComfyUI or choose the CPU.
	ErrNoGPU = errors.New("modelmanager: no supported GPU was found")
	// ErrPinned: the operator pinned the model setting file (--model-config): the managed endpoint cannot be written.
	ErrPinned = modelsettings.ErrPinned
	// ErrEndpointMoved: the engine started on another port than the endpoint knew; the setting was updated, and the call has to be made again.
	ErrEndpointMoved = errors.New("ComfyUI のポートが変わったため設定を更新しました。もう一度実行してください")
)

// InvalidError is a refused input; Message is shown to the user.
type InvalidError = modelsettings.InvalidError

func invalid(format string, args ...any) error {
	return &InvalidError{Message: fmt.Sprintf(format, args...)}
}

// Deps are what the Service needs.
type Deps struct {
	// Layout is the comfyui directory: next to mam.exe on Windows, in the data directory on macOS (store.For).
	Layout store.Layout
	// Catalog is the catalog (nil: catalog.Default()).
	Catalog *catalog.Catalog
	// Jobs and JobTable are the queue the install jobs run on and its table (read for their state).
	Jobs     *jobqueue.Queue
	JobTable *repository.JobRepository
	// Models creates and deletes the models of the bundled endpoint and lists the endpoints.
	Models *localmodels.Service
	// Adapter is the running Model Adapter: the setting the external ComfyUI view reads.
	Adapter *modeladapter.Adapter
	// Keys holds the optional Hugging Face (HuggingFaceProvider) and Civitai (civitai.Provider) tokens.
	Keys credential.Store
	// Backends are the options the external ComfyUI view reads (staging directory).
	Backends localbackends.Options
	Logger   *slog.Logger
	// Nodes are the custom nodes of the allowlist the engine may load (modelmgr/nodes; nil: none): the engine is started with exactly their folders.
	Nodes *nodes.Manager

	// The following default to the real implementations; tests replace them.

	// Platform, Arch and MacOSMajor decide whether the bundled engine exists (engine.Supported); defaults: GOOS, GOARCH, sw_vers.
	Platform, Arch string
	MacOSMajor     func(ctx context.Context) (int, error)
	// Extract unpacks the engine archive (default extract.SevenZip).
	Extract extract.Extractor
	// Fetch are the options of the downloads (client, URL check); Progress is set per download.
	Fetch fetch.Options
	// HFBase is the Hugging Face site the import reads (default hf.DefaultBase; a test points it at a fake), read by the rules of Fetch.
	HFBase string
	// CivitaiOptions replace parts of the downloads from Civitai (a test points them at a fake).
	CivitaiOptions civitai.Options
	// FreeBytes reports the free disk space at a path (default fsutil.FreeBytes).
	FreeBytes func(path string) (uint64, error)
	// Command builds the launch of the engine for a port (default: the installed engine).
	Command func(port int) (proc.Spec, error)
	// StartTimeout and PollEvery tune the start of the engine (defaults of proc.Config).
	StartTimeout time.Duration
	PollEvery    time.Duration
	// GPU lists the adapters and recommends a build (default gpu.DetectSystem).
	GPU     func(ctx context.Context) gpu.Report
	GPULive func(ctx context.Context, mamPID int, engineDir string) gpu.Status // get_gpu_status's reader (nil: gpu.StatusSystem)
	// Comfy looks for a ComfyUI that is already there (default detect.Detect over the user's config directory).
	Comfy func(ctx context.Context) detect.Report
	Now   func() time.Time
}

// Service is the model manager.
type Service struct {
	Deps
	*mmlicense.Book
	cat      *catalog.Catalog
	state    *store.Store
	engine   *engine.Installer
	proc     *proc.Manager
	tracker  *track.Tracker
	bundled  bool
	mu       sync.Mutex
	Recovery recovery.Restarter // restarts the engine that stopped answering
	active   map[string]string  // target -> job id of the queued or running job
	// activeDest is where an import job writes (models/<folder>/<name>), by target.
	activeDest map[string]string
	targets    map[string]*sync.Mutex
	cancels    map[string]context.CancelCauseFunc // job id -> cancel of a running install
	hf         *hf.Client
	Civitai    *civitai.Source     // the Civitai token and the downloads of the catalog's files on Civitai (#1282)
	VRAM       vramcache.Cache     // the memory of the GPU for the judgement of a model (mmview.GPUVRAM)
	LoRAs      *loraimport.Service // the LoRA files the user adds from their own PC (#1119)
}

// New returns the Service. It reads the record (a broken one is an error).
func New(d Deps) (*Service, error) {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	d.Fetch.OnRetry = instlog.RetryLogger(d.Logger, d.Fetch.OnRetry) // every download of the model manager (engine, models, imports) logs its resumes
	if d.Catalog == nil {
		d.Catalog = catalog.Default()
	}
	if d.Platform == "" {
		d.Platform = runtime.GOOS
	}
	if d.Extract == nil {
		d.Extract = extract.SevenZip{}
	}
	if d.GPU == nil {
		d.GPU = gpu.DetectSystem
	}
	if d.Comfy == nil {
		d.Comfy = systemDetect
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	st, err := store.Open(d.Layout)
	if err != nil {
		return nil, err
	}
	s := &Service{Deps: d, Book: mmlicense.New(d.Catalog, st, BundledEndpoint), cat: d.Catalog, state: st, bundled: engine.Supported(d.Catalog.Engine, d.Platform, d.Arch, d.Layout.Root, d.MacOSMajor), tracker: track.New(),
		active: map[string]string{}, activeDest: map[string]string{}, targets: map[string]*sync.Mutex{}, cancels: map[string]context.CancelCauseFunc{}}
	s.Civitai = civitai.New(d.Keys, d.CivitaiOptions)
	s.LoRAs = loraimport.New(loraimport.Deps{Layout: d.Layout, State: st, Now: d.Now, Free: s.free, Supported: s.bundled, Lock: s.lockDests})
	s.hf = hf.New(hf.Options{Base: d.HFBase, HTTP: d.Fetch.Client, CheckURL: d.Fetch.CheckURL, AuthHost: d.Fetch.AuthHost, Token: s.hfToken().Value})
	s.engine = &engine.Installer{Layout: d.Layout, Engine: d.Catalog.Engine, Store: st, Extract: d.Extract, Fetch: d.Fetch, FreeBytes: d.FreeBytes, Now: d.Now, CustomNodes: d.Nodes.Enabled}
	build := d.Command
	if build == nil {
		build = s.engine.Command
	}
	pidFile := ""
	if d.Layout.Root != "" { // an engine that mam left running after a crash is ended by the next Start (model-manager.md §3.4)
		pidFile = d.Layout.PIDPath()
	}
	s.proc = proc.New(proc.Config{
		Build: build, PreferredPort: func() int { return s.state.Get().LastPort }, PIDFile: pidFile,
		StartTimeout: d.StartTimeout, PollEvery: d.PollEvery, Logger: d.Logger,
	})
	return s, nil
}

// lock serializes the jobs of one target (two installs of the same model never write the same file).
func (s *Service) lock(target string) func() {
	s.mu.Lock()
	m, ok := s.targets[target]
	if !ok {
		m = &sync.Mutex{}
		s.targets[target] = m
	}
	s.mu.Unlock()
	m.Lock()
	return m.Unlock
}

// lockDests serializes the installs that write the same files: it takes the lock of every destination (the paths below the data
// directory, compared without case, in one order so that two installs never wait for each other) and returns the unlock. Two
// jobs of different targets (a catalog model and an import, or two imports) that resolve to one file thus run one after the other,
// and the second finds the first one's file and record when it checks the destination again.
func (s *Service) lockDests(rels ...string) func() {
	keys := make([]string, 0, len(rels))
	for _, rel := range rels {
		keys = append(keys, "dest:"+strings.ToLower(rel))
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	unlocks := make([]func(), 0, len(keys))
	for _, k := range keys {
		unlocks = append(unlocks, s.lock(k))
	}
	return func() {
		for i := len(unlocks) - 1; i >= 0; i-- {
			unlocks[i]()
		}
	}
}
