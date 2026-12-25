package refslot_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/suppliedrepo"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
)

const (
	photo     = "\x89PNG\r\n\x1a\nflat pouch"
	generated = "\x89PNG\r\n\x1a\ngenerated"
	plan      = `{"references":[
		{"kind":"product","name":"Pouch","prompt":"A flat square pouch","use_uploaded":true,"source_image":1},
		{"kind":"style","prompt":"Calm palette"},
		{"kind":"keyframe","prompt":"The pouch on a table"}]}`
)

type director struct {
	plan     string
	mu       sync.Mutex
	requests []llm.Request
}

func (d *director) Complete(_ context.Context, _ llm.Agent, req llm.Request) (llm.Response, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.requests = append(d.requests, req)
	return llm.Response{Text: d.plan, Provider: llm.ProviderAnthropic, Model: "fake"}, nil
}

type images struct {
	mu   sync.Mutex
	sent map[string]modeladapter.ImageRequest // by the planned prompt, without the standard constraints the Art Director adds
}

func (i *images) GenerateImage(_ context.Context, _ string, req modeladapter.ImageRequest) (modeladapter.ImageResult, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	planned, _, _ := strings.Cut(req.Prompt, ". Constraints: ")
	i.sent[planned] = req
	return modeladapter.ImageResult{Data: []byte(generated), MimeType: "image/png"}, nil
}

type jobs struct{ job domain.Job }

func (q *jobs) Enqueue(_ context.Context, kind domain.JobKind, payload any) (domain.Job, error) {
	raw, err := json.Marshal(payload)
	q.job = domain.Job{ID: "job", Kind: kind, Payload: raw, Status: domain.JobQueued}
	return q.job, err
}

type chat struct{}

func (chat) Announce(context.Context, string, domain.ChatMessage) error { return nil }

// build makes the Reference Pack of the one Shot of a Project whose Brief holds one product photo.
func build(t *testing.T, mode supplied.Mode, answer string) (*director, *images, []domain.Reference, domain.WorldContext) {
	t.Helper()
	ctx := context.Background()
	db := testdb.Open(t)
	dir := t.TempDir()
	projects, plans, gens := repository.NewProjectRepository(db), repository.NewPlanRepository(db), repository.NewGenerationRepository(db)
	projectID, photoID := domain.NewID(), domain.NewID()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, projectID), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(dir, projectID, "front.png"), []byte(photo), 0o600))
	require.NoError(t, projects.Create(ctx, repository.NewProject{
		Project: domain.Project{ID: projectID, State: domain.StatePlanning, Mode: domain.ModeAuto, ConfirmationLevel: domain.ConfirmKeyCheck,
			ProductionTemplate: domain.TemplateProductCM, QualityPolicy: domain.QualityBalanced},
		Brief:  domain.Brief{Subject: "サプリ", Assets: []string{photoID}},
		Assets: []domain.Asset{{ID: photoID, ProjectID: projectID, Type: domain.AssetImage, FilePath: projectID + "/front.png", MimeType: "image/png"}},
	}))
	require.NoError(t, plans.SavePlan(ctx, projectID,
		domain.ScenePlan{Scenes: []domain.PlannedScene{{Title: "Table", Shots: []domain.PlannedShot{{Objective: "商品を見せる", DurationSeconds: 4}}}}},
		domain.Storyboard{Shots: [][]domain.ShotStoryboard{{{Description: "x"}}}}))
	scenes, err := plans.ListScenes(ctx, projectID)
	require.NoError(t, err)
	shots, err := plans.ListShots(ctx, scenes[0].ID)
	require.NoError(t, err)
	store := suppliedrepo.New(db)
	require.NoError(t, store.SetMode(ctx, projectID, mode))

	art, image, queue := &director{plan: answer}, &images{sent: map[string]modeladapter.ImageRequest{}}, &jobs{}
	backends := modeladapter.Backends{Image: map[domain.ModelName]modeladapter.ImageBackend{}}
	for _, m := range domain.ImageModels() {
		backends.Image[m] = image
	}
	worlds := repository.NewWorldRepository(db)
	orch := generation.New(generation.Deps{
		Generations: gens, World: worlds, Projects: projects, Policies: repository.NewPolicyRepository(db),
		Assets: repository.NewAssetRepository(db), Repairs: repository.NewRepairRepository(db), Chat: chat{}, Jobs: queue, LLM: art,
		Adapter:   modeladapter.New(modeladapter.DefaultConfig(), backends, modeladapter.WithSleep(func(context.Context, time.Duration) error { return nil })),
		AssetsDir: dir, FreeBytes: func(string) (uint64, error) { return 1 << 40, nil }, Supplied: store,
	})
	_, err = orch.StartReferencePack(ctx, shots[0].ID)
	require.NoError(t, err)
	require.NoError(t, orch.Handle(ctx, queue.job))

	ref, err := gens.GetShot(ctx, shots[0].ID)
	require.NoError(t, err)
	world, err := worlds.World(ctx, projectID, ref.Scene.BranchID)
	require.NoError(t, err)
	var files []domain.Reference
	for _, r := range ref.Shot.References() {
		if r.Kind == domain.RefProduct && r.AssetID == photoID {
			r.AssetID = "the supplied photo"
		}
		files = append(files, r)
	}
	return art, image, files, world
}

func data(req modeladapter.ImageRequest) []string {
	var out []string
	for _, in := range req.Inputs {
		out = append(out, string(in.Data))
	}
	return out
}

func TestReferencePack_StrictModeUsesTheSuppliedPhotoAsTheProduct(t *testing.T) {
	art, image, refs, world := build(t, supplied.ModeStrict, plan)

	require.Len(t, art.requests[0].Images, 1, "the Art Director sees the photo")
	assert.Equal(t, photo, string(art.requests[0].Images[0].Data))
	assert.NotContains(t, image.sent, "A flat square pouch", "no product is generated")
	require.Len(t, refs, 3)
	assert.Equal(t, domain.RefProduct, refs[0].Kind)
	assert.Equal(t, "the supplied photo", refs[0].AssetID)
	keyframe := image.sent["The pouch on a table"]
	assert.Equal(t, []string{photo}, data(keyframe))
	assert.Len(t, keyframe.Options.Refs, len(keyframe.Inputs))
	product, ok := world.Product("Pouch")
	require.True(t, ok)
	assert.NotEmpty(t, product.GeometryReferenceAssetID, "the photo is the product's shape in the World State")
}

func TestReferencePack_ArrangeModeGeneratesTheProductFromThePhoto(t *testing.T) {
	_, image, refs, _ := build(t, supplied.ModeArrange, plan)

	product := image.sent["A flat square pouch"]
	assert.Equal(t, []string{photo}, data(product))
	assert.Len(t, product.Options.Refs, 1, "a reference-mode workflow drops an input without a description")
	assert.NotEqual(t, "the supplied photo", refs[0].AssetID)
	keyframe := image.sent["The pouch on a table"]
	assert.Equal(t, []string{generated}, data(keyframe))
	assert.Len(t, keyframe.Options.Refs, 1)
}
