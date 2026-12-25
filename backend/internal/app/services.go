package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/ousiassllc/mam/backend/internal/agent/imagematch"
	"github.com/ousiassllc/mam/backend/internal/agent/jev"
	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/llm/chatgptcodex"
	"github.com/ousiassllc/mam/backend/internal/agent/llm/chatgptsub"
	"github.com/ousiassllc/mam/backend/internal/agent/llm/localllm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/chatgptimage"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/configcheck"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localbackends"
	"github.com/ousiassllc/mam/backend/internal/agent/prompttranslate"
	"github.com/ousiassllc/mam/backend/internal/app/audiowire"
	"github.com/ousiassllc/mam/backend/internal/app/gpuwire"
	"github.com/ousiassllc/mam/backend/internal/app/nodewire"
	"github.com/ousiassllc/mam/backend/internal/app/recoverwork"
	"github.com/ousiassllc/mam/backend/internal/bundlezip"
	"github.com/ousiassllc/mam/backend/internal/chatgpt"
	"github.com/ousiassllc/mam/backend/internal/config"
	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/modellicense"
	"github.com/ousiassllc/mam/backend/internal/fsutil"
	"github.com/ousiassllc/mam/backend/internal/gpugate"
	"github.com/ousiassllc/mam/backend/internal/media/ffmpegdl"
	"github.com/ousiassllc/mam/backend/internal/media/ffwire"
	"github.com/ousiassllc/mam/backend/internal/modelmgr/catalog"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/comfywf"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/videoenhance"
	"github.com/ousiassllc/mam/backend/internal/service/llamaserver"
	"github.com/ousiassllc/mam/backend/internal/service/llmlocal"
	"github.com/ousiassllc/mam/backend/internal/service/localmodels"
	"github.com/ousiassllc/mam/backend/internal/service/localspeech/irodoriwire"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/mmview"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager/wfrefresh"
	"github.com/ousiassllc/mam/backend/internal/service/voicetrain/voicetrainwire"
	"github.com/ousiassllc/mam/backend/internal/service/workflows"
)

// buildServices opens the database, builds every dependency of the services, recovers the work an
// abnormal termination left behind and starts the job queue. cleanup stops and closes all of it in
// the reverse order of construction (queue, services, Judge, database). It is nil on error, where
// buildServices has already released everything it had built. db is the database: the app updater reads
// the job table through it to see whether any work is in flight, and the MCP server keeps its tokens in it.
// ffmpegDL is the ffmpeg download service (serve builds it once and closes it): its directory is the last place the ffmpeg lookup searches.
func buildServices(ctx context.Context, cfg config.Config, logger *slog.Logger, gpt *chatgpt.Service, ffmpegDL *ffmpegdl.Service) (_ *service.Services, _ *repository.DB, _ func(), err error) {
	var closers []func()
	release := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	defer func() {
		if err != nil {
			release()
		}
	}()

	// Leftovers of interrupted imports (tens of GB at most) go first, so the sweep below does not walk them.
	// Both sweeps are best effort: the leftovers are harmless garbage, so a failure is only logged.
	staleImports, err := bundlezip.RemoveStaleImports(cfg.AssetsDir())
	if err != nil {
		logger.Warn("clean stale import directories failed", "err", err)
	}
	if len(staleImports) > 0 {
		logger.Warn("removed stale import directories", "count", len(staleImports))
	}

	// Leftovers of interrupted atomic writes and ffmpeg conversions (".<name>.ffmpeg.tmp" in .previews
	// too) must not be mistaken for finished assets.
	removed, err := fsutil.RemoveStaleTemp(cfg.AssetsDir())
	if err != nil {
		logger.Warn("clean stale temp files failed", "err", err)
	}
	if len(removed) > 0 {
		logger.Warn("removed stale temp files", "count", len(removed))
	}

	db, err := repository.Open(ctx, cfg.DBPath(), logger)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open database: %w", err)
	}
	closers = append(closers, func() {
		if err := db.Close(); err != nil {
			logger.Error("close database", "err", err)
		}
	})

	llmFile, err := settingsFileToLoad(cfg.LLMSettingsFile())
	if err != nil {
		return nil, nil, nil, err
	}
	llmCfg, err := llm.LoadConfig(llmFile)
	if err != nil {
		return nil, nil, nil, err
	}
	keys := credential.NewKeyring()
	llmPath, llmPinned := cfg.LLMSettingsFile()
	llmLocal := llmlocal.New(llmPath, llmPinned, keys, nil)
	llmBackends := llm.NewBackends(llmCfg, keys, nil)
	localllm.Add(llmBackends, keys, nil, llmLocal.BaseURL, localllm.WithManaged(llmLocal)) // the local OpenAI-compatible server (#1008); its address applies at once; or mam's own llama.cpp
	chatgptsub.Add(llmBackends, llmCfg, gpt.Official(), nil)                               // the ChatGPT plan provider; its sign-in is not an API key
	chatgptcodex.Add(llmBackends, llmCfg, gpt.Codex())                                     // the same plan through the Codex app-server (workspace accounts)
	reasoning := llm.NewClient(llmCfg, llmBackends, llm.WithLogger(logger))

	// The saved ComfyUI workflows are models of the settings: the routes of models.json may name them.
	if err := workflows.Publish(ctx, comfywf.New(db), logger); err != nil {
		return nil, nil, nil, err
	}
	modelPath, modelPinned := cfg.ModelSettingsFile()
	modelFile, err := settingsFileToLoad(modelPath, modelPinned)
	if err != nil {
		return nil, nil, nil, err
	}
	modelCfg, err := configcheck.Load(modelFile)
	if err != nil {
		return nil, nil, nil, err
	}
	// The bundled ComfyUI starts on the first call of one of its models (modelmanager.Service.Prepare); the manager
	// is built after the queue it needs, so the hook finds it through a pointer.
	var manager atomic.Pointer[modelmanager.Service]
	var models *modeladapter.Adapter
	backendOpts := localbackends.Options{
		StagingDir:   filepath.Join(cfg.AssetsDir(), ".staging"),
		ChatGPTImage: chatgptimage.New(gpt, chatgptimage.Options{}), ChatGPTImageEnabled: gpt.ImageEnabled,
	}
	releaseGPU := gpuwire.Wire(gpuwire.Deps{LLM: llmLocal, Manager: manager.Load, Models: func() *modeladapter.Adapter { return models }, Logger: logger}, &backendOpts)
	models = modeladapter.New(modelCfg, localbackends.Build(modelCfg, keys, backendOpts), modeladapter.WithLogger(logger))
	models.GPU = gpugate.Default
	backendOpts.Publish(modelCfg)
	// The subscription's image model is listed only while it is on: the switch republishes the list.
	gpt.SetOnImageChange(func() { backendOpts.Publish(models.Config()) })
	localModels := localmodels.New(localmodels.Deps{
		Path: modelPath, Pinned: modelPinned, Keys: keys, Adapter: models, Backends: backendOpts, Logger: logger,
	})

	// The one ffmpeg of every service: empty while it is missing, looked for again when a path is saved or ffmpeg is downloaded (ffwire).
	previews := ffwire.Start(newFFmpegSettings(cfg, ffmpegDL).Look, ffmpegDL.SetOnChange, logger)

	judging, err := newJudgeSetup(cfg, previews, logger)
	if err != nil {
		return nil, nil, nil, err
	}
	closers = append(closers, judging.close)

	jevCfg, err := jev.LoadConfig(cfg.JevConfigPath)
	if err != nil {
		return nil, nil, nil, err
	}
	// The Jev shadow run of the Repair Agent works once a TypeSafe API key is stored (credential provider "typesafe").
	shadow, err := jev.New(jevCfg, keys, nil)
	if err != nil {
		return nil, nil, nil, err
	}

	jobTable := repository.NewJobRepository(db)
	jobs := jobqueue.New(jobTable, jobqueue.Options{Logger: logger, Explain: mmview.Failure})
	// The model manager and the local runtimes are built before the services: the Audio Director speaks with GPT-SoVITS through them.
	mgr, err := newModelManager(localModels, models, jobs, jobTable, keys, backendOpts, cfg.DataDir, logger)
	if err != nil {
		return nil, nil, nil, err
	}
	manager.Store(mgr)
	nodeSvc, installNext := nodewire.New(jobs, jobTable, mgr, logger) // the custom nodes' jobs first, the runtimes' wrap them
	var voiceRoot atomic.Pointer[string]                              // the directory of the trained voices, known once the services are built
	rts, ollama, err := newLocalRuntimes(jobs, jobTable, installNext, voicetrainwire.Env(func() string {
		if p := voiceRoot.Load(); p != nil {
			return *p
		}
		return ""
	}), logger)
	if err != nil {
		return nil, nil, nil, err
	}
	guard := irodoriwire.Guard(mgr).MakeRoom
	// "この PC の llama.cpp を使う" (#1008) and "Ollama" (#1105): the servers the provider "local" can be sent to; the Ollama answers to every model it holds, and has no key
	llmLocal.SetManaged(llamaserver.Server{Runtime: rts, MakeRoom: guard, Catalog: llamaserver.LlamaCatalog(rts)})
	llmLocal.SetManagedOllama(llamaserver.Server{Runtime: rts, ID: llamaserver.OllamaID, Label: "Ollama", NoKey: true, MakeRoom: guard, Models: ollama.Names, Catalog: ollama.Choices})
	// Job handlers are registered by service.New (the plan job) and by the features that add more kinds.
	// The services are built before the queue starts: they subscribe to job changes.
	services := service.New(service.Deps{
		DB:            db,
		Jobs:          jobs,
		Credentials:   keys,
		LLM:           reasoning,
		Models:        models,
		Logger:        logger,
		AssetsDir:     cfg.AssetsDir(),
		Frames:        judging.frames,
		Faces:         judging.engine(),
		Judge:         judging.config,
		Jev:           shadow,
		Media:         previews,
		Audio:         audiowire.Providers(keys, rts, mgr, previews),
		AudioSettings: newAudioSettings(cfg, rts, keys), // read at every run
	})
	services.LocalModels, services.Ollama = localModels, ollama
	services.FFmpeg = previews
	services.LLMClient, services.LLMLocal = reasoning, llmLocal
	closers = append(closers, services.Close) // runs after jobs.Stop: no job change wakes the workers any more
	services.ModelManager = mgr
	services.LocalRuntimes = rts
	root := services.VoiceRef.WeightsRoot()
	voiceRoot.Store(&root)
	services.VoiceTrain = voicetrainwire.New(rts, mgr, services.VoiceRef, previews, cfg.AssetsDir(), logger)
	closers = append(closers, services.VoiceTrain.Close) // a training in flight is cancelled and its files removed; before the runtimes close
	services.ModelNodes = nodeSvc
	// An adult model is refused while the age confirmation is off: by every generation (Shot, Reference Pack, the trial
	// generations) even when an assignment still points at it. The same predicate leaves it out of the assignment choices (SetHidden).
	models.Gate.Set(func(m domain.ModelName) bool { return mgr.HidesModel(string(m)) })
	models.Usable.SetAdult(mmview.Adult(mgr)) // what a generation reads to choose its models (#1113): who is an adult model, whether the file is pinned
	models.Usable.SetPinned(modelPinned)
	modellicense.SetResolver(mgr.LicenseOf) // what the screens and tools say of a local model's commercial use (#928)
	modellicense.SetDefaultFilter(mgr.DefaultFilter)
	services.Gentest = newGentest(cfg, db, jobs, models, services, prompttranslate.FromClient(reasoning), imagematch.FromClient(reasoning, judging.engine(), models.Config().Gentest.Face()), judging.faces, videoenhance.Wire(keys, previews), logger)
	models.Usable.SetAvailability(services.Gentest.Availability) // the judgement the model lists and the assignment screen show: no key, not signed in, not installed (#1013)
	services.Workflows = newWorkflows(cfg, db, localModels, models, mgr, services.Projects, keys, backendOpts, logger)
	services.Workflows.Prepare, services.Workflows.Unresponsive = releaseGPU, backendOpts.Unresponsive
	closers = append(closers, mgr.Close, rts.Close) // after jobs.Stop too: the engine and the runtimes outlive the jobs that call them
	// Before any job runs: a runtime install that the queue resumes is using the directories this cleans.
	rts.CleanLeftovers()
	services.VoiceRef.CleanFinetunes(ctx) // the weights a stop in the middle of a keep left, before any training can start
	if err := recoverwork.Run(ctx, services, jobs, logger); err != nil {
		return nil, nil, nil, err
	}
	services.Gentest.OnStartup(ctx) // after the queue failed the interrupted jobs: settles the results they left
	jobs.Start(ctx)
	closers = append(closers, jobs.Stop)
	nodeSvc.OnStartup() // before the engine starts: it removes what an interrupted install left in custom_nodes
	mgr.OnStartup(ctx)
	wfrefresh.Refresh(ctx, localModels, mgr, catalog.Default(), modelmanager.BundledEndpoint, logger.Warn) // after the endpoint is registered: the workflows the catalog got after an install (#990), then the old copies
	rts.OnStartup(ctx)
	return services, db, release, nil
}

// settingsFileToLoad is the path to hand to llm.LoadConfig / configcheck.Load: a pinned file (the
// operator named it) as it is, so a missing one is an error; the default file of the data directory only
// when it exists, where "" selects the defaults. Any other failure to reach it is an error, as it is for a pinned file.
func settingsFileToLoad(path string, pinned bool) (string, error) {
	if pinned {
		return path, nil
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", fmt.Errorf("settings file %s: %w", path, err)
	}
	return path, nil
}
