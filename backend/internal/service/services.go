// Package service is the application service layer. It implements use cases on
// top of agent and repository and is the only thing web/handler talks to.
package service

import (
	"context"
	"log/slog"

	"github.com/ousiassllc/mam/backend/internal/agent/audiodirector"
	"github.com/ousiassllc/mam/backend/internal/agent/briefing"
	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/jobqueue"
	"github.com/ousiassllc/mam/backend/internal/agent/judge"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/repair"
	"github.com/ousiassllc/mam/backend/internal/credential"
	"github.com/ousiassllc/mam/backend/internal/facesim"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/service/audiosettings"
	"github.com/ousiassllc/mam/backend/internal/service/chatops"
	"github.com/ousiassllc/mam/backend/internal/service/gentest"
	"github.com/ousiassllc/mam/backend/internal/service/healthsvc"
	"github.com/ousiassllc/mam/backend/internal/service/judgefeatures"
	"github.com/ousiassllc/mam/backend/internal/service/llmlocal"
	"github.com/ousiassllc/mam/backend/internal/service/localmodels"
	"github.com/ousiassllc/mam/backend/internal/service/localruntime"
	"github.com/ousiassllc/mam/backend/internal/service/modelmanager"
	"github.com/ousiassllc/mam/backend/internal/service/modelnodes"
	"github.com/ousiassllc/mam/backend/internal/service/ollamapull"
	"github.com/ousiassllc/mam/backend/internal/service/promotion"
	"github.com/ousiassllc/mam/backend/internal/service/shotaudiosvc"
	"github.com/ousiassllc/mam/backend/internal/service/stylesvc"
	"github.com/ousiassllc/mam/backend/internal/service/suppliedphotos"
	"github.com/ousiassllc/mam/backend/internal/service/variantsvc"
	"github.com/ousiassllc/mam/backend/internal/service/voicerefsvc"
	"github.com/ousiassllc/mam/backend/internal/service/voicetrain"
	"github.com/ousiassllc/mam/backend/internal/service/workflows"
)

// Deps are the infrastructure dependencies wired once in cmd/server.
type Deps struct {
	DB          *repository.DB
	Jobs        *jobqueue.Queue
	Credentials credential.Store
	Logger      *slog.Logger
	// AssetsDir is where uploaded files are stored (config.AssetsDir). Uploads fail when empty.
	AssetsDir string
	// Briefing extracts the Creative Brief from chat messages. Nil selects briefing.RuleExtractor.
	Briefing briefing.Extractor
	// LLM is the Reasoning LLM Adapter of the AUTO pipeline; nil (or nil Jobs) turns it off: Projects stay in DRAFT.
	LLM llm.Completer
	// Models is the Model Adapter that generates images and videos; Takes and Reference Packs need it, LLM and Jobs.
	Models *modeladapter.Adapter
	// FreeBytes reports the free disk space at a path. Nil selects fsutil.FreeBytes.
	FreeBytes func(path string) (uint64, error)
	// Frames samples frames from Takes (ffmpeg). The AI Video Judge is available only when it, LLM and Jobs are all set.
	Frames judge.FrameSource
	// Faces is the local face engine of the Face Identity Similarity. Nil: Takes are judged qualitatively only.
	Faces facesim.Engine
	// Media is ffmpeg / ffprobe for the Take previews (4K proxies, thumbnails) and Partial Take Use; nil: none of them.
	Media *media.Tools
	// Judge is the AI Video Judge setting. The zero value selects judge.DefaultConfig.
	Judge judge.Config
	// Jev is the TypeSafe Jev client of the Repair Agent's shadow run. Nil: no shadow run.
	Jev repair.Shadow
	// Decisions are the decision models of the roles (decision.json). Nil: no role is assigned.
	Decisions *decision.Client
	// Audio are the vendors of the Audio Director: ElevenLabs (TTS, cloned voices, Music, Sound Effects) and Sync Labs (Lip Sync). It needs Audio.Speech and Media; a missing Music / Sounds / LipSync leaves that layer out.
	Audio         audiodirector.Providers
	AudioSettings *audiosettings.Service // the saved audio providers (the settings screen and MCP write them)
}

// Services is the DI root handed to router.New: one field per feature and one line in wiring.services (wiring.go).
type Services struct {
	Health        *healthsvc.Service
	Credentials   *CredentialService
	Projects      *ProjectService
	Chat          *ChatService
	Plans         *PlanService
	Generation    *GenerationService
	World         *WorldService
	Director      *DirectorService
	Policy        *PolicyService
	Styles        *stylesvc.Service       // the Style Preset setting of a Project
	Supplied      *suppliedphotos.Service // how supplied photos are treated (spec/spec.md §10.2)
	Features      *judgefeatures.Service  // the optional abilities of the Judge and the Repair Agent per Project (spec/spec.md §12.6)
	Drafts        *promotion.Service      // draft generation and promotion (#1305)
	Judge         *JudgeService
	Repair        *RepairService
	Continue      *ContinueService
	Reference     *ReferenceService
	Trace         *TraceService
	Versions      *VersionService
	Bundle        *BundleService
	Series        *SeriesService
	Takes         *TakeService
	Notes         *NoteService
	Branch        *BranchService
	Review        *ReviewService
	Editor        *EditorService
	Brand         *BrandService
	Analytics     *AnalyticsService
	LocalModels   *localmodels.Service  // ComfyUI / OpenAI-compatible endpoints and models; the app sets it
	ModelManager  *modelmanager.Service // bundled ComfyUI engine, model catalog; the app sets it
	LocalRuntimes *localruntime.Service // local AI runtimes (GPT-SoVITS): install, start, stop, status; the app sets it
	Ollama        *ollamapull.Service   // the models of the Ollama that mam manages (#1105): list, pull, delete; the app sets it
	ModelNodes    *modelnodes.Service   // custom nodes of the allowlist for the bundled ComfyUI: install, remove, status; the app sets it
	Gentest       *gentest.Service      // generation test: batches of generations outside any Project, history, import; the app sets it
	Workflows     *workflows.Service    // ComfyUI workflows saved in mam (node screen, models, MCP); the app sets it
	VoiceRef      *voicerefsvc.Service  // the reference voice of a Character (F-20, F-29) and the speaker -> voice lookup
	ShotAudio     *shotaudiosvc.Service // the audio asset a Shot is made from (a speech-to-video model, #1153): set, clear and show it
	Variants      *variantsvc.Service   // the plan variants of a Project (#1302)
	VoiceTrain    *voicetrain.Service   // the fine-tuning of a Character's voice (#936): its clips, its trainings; the app sets it
	LLMLocal      *llmlocal.Service     // the local OpenAI-compatible LLM server's address and key (#1008); the app sets it
	LLMClient     *llm.Client           // the Reasoning LLM Adapter the Agents call; the app sets it (a saved LLM assignment is applied to it at once)
	FFmpeg        *media.Tools          // the ffmpeg / ffprobe of every service (Deps.Media); the app sets it and Reloads it when ffmpeg is set up
}

// ChatOps are the chat operations of the global settings (#1140): service/chatwire fills them at start, a test of the chat adds its own.
func (s *Services) ChatOps() *chatops.Runtime { return s.Director.chatOps }

// Close waits for the follow-ups of job changes (first: they wake the workers), stops the workers and kills the preview conversions. Call it on shutdown, after the job queue stopped.
func (s *Services) Close() {
	s.Takes.followUps.Close()
	s.Takes.previews.Close()
	s.Editor.Close()
	s.Takes.replans.Close()
}

// Recover puts Shots left GENERATING, REPAIRING or JUDGING by an abnormal termination back to PLANNING. It MUST run
// after New and before the job queue starts, twice: before the queue resolves its running jobs (their generate jobs are
// then failed by it) and after (a judge job it failed leaves its Shot JUDGING with no handler to release it). A Shot with a job that will still run keeps its state.
func (s *Services) Recover(ctx context.Context) (int, error) {
	return s.Generation.shots.ResetStaleShots(ctx)
}

// New builds every service from deps. When deps.Jobs is set, job status changes refresh
// the progress cards in the chat; New therefore MUST run before deps.Jobs.Start. The order is the dependency order:
// an agent is wired after the agents it holds, and the queue's OnChange callback last (see wiring).
func New(deps Deps) *Services {
	w := newWiring(deps)
	w.wirePlan()
	w.wireJudge()
	w.wireGeneration()
	w.wireRepair()
	w.wireDirector()
	w.wireContinuity()
	w.wireEditor()
	w.wireReplanning()
	w.watchJobs()
	return w.services()
}
