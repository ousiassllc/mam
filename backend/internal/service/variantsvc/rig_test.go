package variantsvc_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg"
	"github.com/ousiassllc/mam/backend/internal/agent/orchestrator"
	"github.com/ousiassllc/mam/backend/internal/agent/orchestrator/genstage"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/genapprovalrepo"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
	"github.com/ousiassllc/mam/backend/internal/service/audiosettings"
	"github.com/ousiassllc/mam/backend/internal/service/variantsvc"
)

// The rig runs the real Service, Orchestrator, Gate and repositories over a test database. The LLM, the chat and the Generation
// Orchestrator are fakes: nothing is generated, the fake generator only records what it was asked to start.

const forbidden = "絶対に治る"

func pattern(angle, hook string) string {
	return fmt.Sprintf(`{"angle":%q,"hook":%q,"intent":"目的に効く","concept":{"title":%q,"logline":"l","concept":"c","protagonist":"美容液","structure":[{"name":"フック","description":"d","duration_seconds":3}]}}`, angle, hook, angle+"の企画")
}

type fakeLLM struct {
	mu      sync.Mutex
	angles  [][]string // the answers to the angle requests, in order
	prompts []string   // every prompt of the proposal: the angle requests and the scripts
}

func (l *fakeLLM) Complete(_ context.Context, agent llm.Agent, req llm.Request) (llm.Response, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	text := ""
	switch {
	case agent == llm.AgentProducer && strings.Contains(req.System, `"patterns"`):
		l.prompts = append(l.prompts, req.User)
		text = `{"patterns":[` + strings.Join(l.angles[0], ",") + `]}`
		if len(l.angles) > 1 {
			l.angles = l.angles[1:]
		}
	case agent == llm.AgentWriter:
		l.prompts = append(l.prompts, req.User)
		text = `{"title":"脚本","scenes":[{"title":"朝","description":"光が差す","dialogue":["美咲: おはよう"]}]}`
	case agent == llm.AgentDirector:
		text = `{"scenes":[{"title":"S1","shots":[{"objective":"o1","duration_seconds":5},{"objective":"o2","duration_seconds":5}]}]}`
	case agent == llm.AgentStoryboard:
		text = `{"scenes":[{"shots":[{"description":"f1"},{"description":"f2"}]}]}`
	}
	return llm.Response{Text: text, Provider: llm.ProviderAnthropic, Model: "fake"}, nil
}

type fakeChat struct{}

func (fakeChat) RequestApproval(context.Context, string, domain.Checkpoint, string, string) (bool, error) {
	return false, nil
}
func (fakeChat) Announce(context.Context, string, domain.ChatMessage) error { return nil }
func (fakeChat) Supersede(context.Context, string, string, string) (bool, error) {
	return false, nil
}
func (fakeChat) RaiseEscalationCard(context.Context, string, domain.CardBody, string) error {
	return nil
}

type fakeGen struct {
	gens *repository.GenerationRepository
	jobs *repository.JobRepository

	mu    sync.Mutex
	shots []string
}

func (g *fakeGen) StartReferencePack(ctx context.Context, shotID string) (domain.Job, error) {
	return g.start(ctx, shotID)
}

func (g *fakeGen) StartByPolicy(ctx context.Context, shotID, _ string, _ []domain.SpecPart) (domain.Job, error) {
	return g.start(ctx, shotID)
}

func (g *fakeGen) UsesCandidates(context.Context, domain.Shot) (bool, error) { return false, nil }

func (g *fakeGen) start(ctx context.Context, shotID string) (domain.Job, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, err := g.gens.StartShot(ctx, shotID); err != nil {
		return domain.Job{}, err
	}
	payload, _ := json.Marshal(map[string]string{"shot_id": shotID})
	job, err := g.jobs.Create(ctx, domain.JobGenerate, payload)
	g.shots = append(g.shots, shotID)
	return job, err
}

func (g *fakeGen) started() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.shots...)
}

type planJobs struct {
	mu    sync.Mutex
	queue []domain.Job
}

func (j *planJobs) Enqueue(_ context.Context, kind domain.JobKind, payload any) (domain.Job, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	raw, err := json.Marshal(payload)
	job := domain.Job{ID: domain.NewID(), Kind: kind, Payload: raw}
	j.queue = append(j.queue, job)
	return job, err
}

type rig struct {
	t        *testing.T
	ctx      context.Context
	db       *repository.DB
	assets   string
	projects *repository.ProjectRepository
	plans    *repository.PlanRepository
	llm      *fakeLLM
	gen      *fakeGen
	jobs     *planJobs
	orch     *orchestrator.Orchestrator
	svc      *variantsvc.Service
	exported []string
	failed   map[string]bool // the Projects whose planning stopped
	audio    func(context.Context, string, audiosettings.Video) (float64, error)
}

// newRig wires the rig; local makes every model of the settings one of this PC (free).
func newRig(t *testing.T, local bool) *rig {
	t.Helper()
	db := testdb.Open(t)
	r := &rig{
		t: t, failed: map[string]bool{}, ctx: context.Background(), db: db, assets: t.TempDir(), projects: repository.NewProjectRepository(db), plans: repository.NewPlanRepository(db), jobs: &planJobs{},
		llm: &fakeLLM{angles: [][]string{{pattern("朝の習慣", "光"), pattern("成分の物語", "一滴"), pattern("夜の対比", "鏡")}}},
	}
	r.gen = &fakeGen{gens: repository.NewGenerationRepository(db), jobs: repository.NewJobRepository(db)}
	cfg := modeladapter.DefaultConfig()
	if local {
		cfg = localConfig(cfg)
	}
	gate := genstage.New(genstage.Deps{
		Projects: r.projects, Plans: r.plans, Gens: r.gen.gens, Policies: repository.NewPolicyRepository(db), Jobs: r.gen.jobs,
		Repo: genapprovalrepo.New(db), Chat: fakeChat{},
	})
	gate.SetGenerator(r.gen, func() modeladapter.Config { return cfg })
	r.svc = variantsvc.New(variantsvc.Deps{
		DB: db, LLM: r.llm, Gate: gate, AssetsDir: r.assets,
		Planning: func(id string) bool { return !r.failed[id] },
		Audio: func(ctx context.Context, id string, v audiosettings.Video) (float64, error) {
			if r.audio == nil {
				return 0, nil
			}
			return r.audio(ctx, id, v)
		},
		Kick:   func(ctx context.Context, id string) { require.NoError(t, r.orch.Kick(ctx, id)) },
		Export: func(_ context.Context, id string) error { r.exported = append(r.exported, id); return nil },
	})
	r.orch = orchestrator.New(orchestrator.Deps{
		Projects: r.projects, Plans: r.plans, ChatRepo: repository.NewChatRepository(db), Chat: fakeChat{}, Jobs: r.jobs, LLM: r.llm, Gate: gate, Hold: r.svc.Hold,
	})
	return r
}

func localConfig(cfg modeladapter.Config) modeladapter.Config {
	video := domain.ModelName(localcfg.ID(localcfg.KindComfyUI, "pc", "video"))
	image := domain.ModelName(localcfg.ID(localcfg.KindComfyUI, "pc", "image"))
	cfg.Endpoints = map[string]localcfg.Endpoint{"pc": {Kind: localcfg.KindComfyUI}}
	cfg.LocalModels = map[string]localcfg.Model{"pc/video": {Media: localcfg.MediaVideo}, "pc/image": {Media: localcfg.MediaImage}}
	for q, route := range cfg.Policies {
		route.Primary.Model, route.Fallback.Model = video, video
		cfg.Policies[q] = route
	}
	for p, route := range cfg.Images {
		route.Primary.Model, route.Fallback.Model = image, image
		cfg.Images[p] = route
	}
	return cfg
}

// run handles every queued plan job.
func (r *rig) run() {
	r.t.Helper()
	for {
		r.jobs.mu.Lock()
		if len(r.jobs.queue) == 0 {
			r.jobs.mu.Unlock()
			return
		}
		job := r.jobs.queue[0]
		r.jobs.queue = r.jobs.queue[1:]
		r.jobs.mu.Unlock()
		require.NoError(r.t, r.orch.Handle(r.ctx, job))
	}
}

func (r *rig) exec(query string, args ...any) {
	r.t.Helper()
	require.NoError(r.t, r.db.Write(r.ctx, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, query, args...)
		return err
	}))
}

func (r *rig) count(query string, args ...any) (n int) {
	r.t.Helper()
	require.NoError(r.t, r.db.Reader().QueryRow(query, args...).Scan(&n))
	return n
}

// source is an AUTO Project with a complete Brief, one product image and a LOCK forbidden expression.
func (r *rig) source() string {
	r.t.Helper()
	id := domain.NewID()
	require.NoError(r.t, r.projects.Create(r.ctx, repository.NewProject{
		Project: domain.Project{
			ID: id, State: domain.StateDraft, Mode: domain.ModeAuto, ConfirmationLevel: domain.ConfirmFullAuto,
			ProductionTemplate: domain.TemplateProductCM, QualityPolicy: domain.QualityBalanced,
		},
		Brief: domain.Brief{ContentType: "商品CM", Objective: "Instagram広告", Subject: "美容液", Target: "20代", Duration: "10秒", AspectRatio: "9:16", Mood: "高級", Assets: []string{"img-" + id}},
	}))
	require.NoError(r.t, os.MkdirAll(filepath.Join(r.assets, id), 0o700))
	r.exec(`INSERT INTO asset (id, project_id, type, file_path) VALUES (?, ?, 'image', ?)`, "img-"+id, id, id+"/serum.png")
	r.exec(`INSERT INTO product (id, project_id, name, geometry_reference_asset_id) VALUES (?, ?, '美容液', ?)`, "prod-"+id, id, "img-"+id)
	r.exec(`INSERT INTO brand_constraint (id, project_id, type, value) VALUES (?, ?, 'forbidden_expression', ?)`, "brand-"+id, id, `{"text":"`+forbidden+`"}`)
	return id
}

func (r *rig) propose(projectID string) variantsvc.Proposal {
	r.t.Helper()
	p, err := r.svc.Propose(r.ctx, projectID, 3)
	require.NoError(r.t, err)
	return p
}

func (r *rig) view(projectID string) variantsvc.View {
	r.t.Helper()
	v, err := r.svc.View(r.ctx, projectID)
	require.NoError(r.t, err)
	return v
}
