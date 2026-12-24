package refgate_test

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

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/refreview"
	"github.com/ousiassllc/mam/backend/internal/domain/supplied"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/suppliedrepo"
	"github.com/ousiassllc/mam/backend/internal/repository/testdb"
)

const (
	front = "\x89PNG\r\n\x1a\nfront of the pouch"
	logo  = "\x89PNG\r\n\x1a\nlogo only"
)

const plan = `{"references":[
	{"kind":"product","name":"Pouch","prompt":"A flat pouch","use_uploaded":true},
	{"kind":"keyframe","prompt":"The pouch on a table"}]}`

type director string

func (d director) Complete(context.Context, llm.Agent, llm.Request) (llm.Response, error) {
	return llm.Response{Text: string(d), Provider: llm.ProviderAnthropic, Model: "fake"}, nil
}

type images struct {
	mu   sync.Mutex
	made int
}

func (i *images) GenerateImage(context.Context, string, modeladapter.ImageRequest) (modeladapter.ImageResult, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.made++
	return modeladapter.ImageResult{Data: []byte("\x89PNG\r\n\x1a\nanother product"), MimeType: "image/png"}, nil
}

type jobs struct{ job domain.Job }

func (q *jobs) Enqueue(_ context.Context, kind domain.JobKind, payload any) (domain.Job, error) {
	raw, err := json.Marshal(payload)
	q.job = domain.Job{ID: "job", Kind: kind, Payload: raw, Status: domain.JobQueued}
	return q.job, err
}

type chat struct {
	mu    sync.Mutex
	cards []string
}

func (c *chat) Announce(_ context.Context, _ string, m domain.ChatMessage) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if m.Kind == domain.KindKeyframe {
		c.cards = append(c.cards, m.Content)
	}
	return nil
}

// judge classifies the images ("logo" for the logo) and rejects every generated candidate.
type judge struct{}

func (judge) Configured(decision.Role) bool { return true }

func (judge) Decide(_ context.Context, role decision.Role, req decision.Request) (decision.Result, error) {
	answers := map[string]decision.Answer{}
	if role == decision.RoleAssetClassifier {
		for i, img := range req.Images {
			class := "front"
			if strings.Contains(string(img.Data), "logo") {
				class = "logo"
			}
			answers["image_"+string(rune('1'+i))] = decision.Answer{Choice: class, Confidence: 1}
		}
	} else {
		answers["verdict"] = decision.Answer{Choice: "different", Confidence: 1}
	}
	return decision.Result{Model: "judge", Answers: answers}, nil
}

type rig struct {
	orch   *generation.Orchestrator
	gens   *repository.GenerationRepository
	images *images
	chat   *chat
	shotID string
	photos []string // asset IDs: the logo first, then the front view
}

func newRig(t *testing.T, mode supplied.Mode) rig {
	t.Helper()
	return newRigWith(t, mode, plan)
}

func newRigWith(t *testing.T, mode supplied.Mode, answer director) rig {
	t.Helper()
	ctx := context.Background()
	db, dir := testdb.Open(t), t.TempDir()
	projects, plans, gens := repository.NewProjectRepository(db), repository.NewPlanRepository(db), repository.NewGenerationRepository(db)
	projectID := domain.NewID()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, projectID), 0o750))
	var assets []domain.Asset
	var ids []string
	for i, data := range []string{logo, front} {
		a := domain.Asset{ID: domain.NewID(), ProjectID: projectID, Type: domain.AssetImage, FilePath: projectID + "/" + string(rune('a'+i)) + ".png", MimeType: "image/png"}
		require.NoError(t, os.WriteFile(filepath.Join(dir, a.FilePath), []byte(data), 0o600))
		assets, ids = append(assets, a), append(ids, a.ID)
	}
	require.NoError(t, projects.Create(ctx, repository.NewProject{
		Project: domain.Project{ID: projectID, State: domain.StatePlanning, Mode: domain.ModeAuto, ConfirmationLevel: domain.ConfirmKeyCheck,
			ProductionTemplate: domain.TemplateProductCM, QualityPolicy: domain.QualityBalanced},
		Brief: domain.Brief{Subject: "サプリ", Assets: ids}, Assets: assets,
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

	r := rig{gens: gens, images: &images{}, chat: &chat{}, shotID: shots[0].ID, photos: ids}
	backends := modeladapter.Backends{Image: map[domain.ModelName]modeladapter.ImageBackend{}}
	for _, m := range domain.ImageModels() {
		backends.Image[m] = r.images
	}
	queue := &jobs{}
	r.orch = generation.New(generation.Deps{
		Generations: gens, World: repository.NewWorldRepository(db), Projects: projects, Policies: repository.NewPolicyRepository(db),
		Assets: repository.NewAssetRepository(db), Repairs: repository.NewRepairRepository(db), Chat: r.chat, Jobs: queue, LLM: answer, Decisions: judge{},
		Adapter:   modeladapter.New(modeladapter.DefaultConfig(), backends, modeladapter.WithSleep(func(context.Context, time.Duration) error { return nil })),
		AssetsDir: dir, FreeBytes: func(string) (uint64, error) { return 1 << 40, nil }, Supplied: store,
	})
	_, err = r.orch.StartReferencePack(ctx, r.shotID)
	require.NoError(t, err)
	require.NoError(t, r.orch.Handle(ctx, queue.job))
	return r
}

func (r rig) references(t *testing.T) (repository.ShotRef, map[domain.ReferenceKind]domain.Reference) {
	t.Helper()
	ref, err := r.gens.GetShot(context.Background(), r.shotID)
	require.NoError(t, err)
	out := map[domain.ReferenceKind]domain.Reference{}
	for _, x := range ref.Shot.References() {
		out[x.Kind] = x
	}
	return ref, out
}

func TestReferencePack_RejectedImagesAreReplacedByTheSuppliedFrontViewAndSaySo(t *testing.T) {
	r := newRig(t, supplied.ModeArrange)

	_, refs := r.references(t)
	for _, kind := range []domain.ReferenceKind{domain.RefProduct, domain.RefKeyframe} {
		ref := refs[kind]
		assert.Equal(t, r.photos[1], ref.AssetID, "%s: the front view, not the logo that was listed first", kind)
		require.NotNil(t, ref.Review)
		assert.Equal(t, refreview.Fallback, ref.Review.Status)
		assert.Equal(t, 3, ref.Review.Attempts)
	}
	assert.Equal(t, 6, r.images.made, "two references, one attempt and two retries each")
	require.Len(t, r.chat.cards, 2)
	assert.Contains(t, r.chat.cards[0], "支給写真")
	assert.Contains(t, r.chat.cards[0], "品質ゲート: 3回生成しても通らず")
}

// The supplied photos may show a person or a place: without a product reference made from one of them, none is the truth of the product.
func TestReferencePack_PhotosThatDoNotShowTheProductNeverReplaceAReference(t *testing.T) {
	r := newRigWith(t, supplied.ModeStrict, director(strings.Replace(plan, `"use_uploaded":true`, `"use_uploaded":false`, 1)))

	_, refs := r.references(t)

	assert.Equal(t, 2, r.images.made, "nothing is made again")
	for _, kind := range []domain.ReferenceKind{domain.RefProduct, domain.RefKeyframe} {
		assert.NotContains(t, r.photos, refs[kind].AssetID, kind)
		assert.Nil(t, refs[kind].Review, kind)
	}
}

func TestRegenerate_ReferenceRebuildMakesThePackAgainBeforeTheTake(t *testing.T) {
	ctx := context.Background()
	r := newRig(t, supplied.ModeStrict)
	_, err := r.gens.SavePromptedSpec(ctx, r.shotID, domain.ShotSpec{ShotObjective: "x", Camera: domain.SpecCamera{Framing: "wide"}}, nil, nil)
	require.NoError(t, err)
	before := r.images.made
	ref, refs := r.references(t)
	assert.Equal(t, r.photos[1], refs[domain.RefProduct].AssetID, "the strict mode uses the front view")

	_, err = r.orch.Regenerate(ctx, ref, generation.Regeneration{Action: domain.RepairReferenceRebuild})
	require.Error(t, err, "there is no video backend: only the rebuild can run")
	assert.Greater(t, r.images.made, before)
}
