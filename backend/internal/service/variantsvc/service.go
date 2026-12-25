// Package variantsvc is the use case of the plan variants (Issue #1302, spec/spec.md §16.1): propose several differently angled
// Concept / Script patterns of a Project's Brief, compare them, generate the chosen ones (each in a Project of its own, after the
// combined estimate is confirmed) and export their deliverables as one submission set. It does not import package service, which
// builds it; web and MCP turn its errors into theirs.
package variantsvc

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/ousiassllc/mam/backend/internal/agent/genplan"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
	"github.com/ousiassllc/mam/backend/internal/agent/orchestrator/genstage"
	"github.com/ousiassllc/mam/backend/internal/agent/planning"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/previewcache"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/genapprovalrepo"
	"github.com/ousiassllc/mam/backend/internal/repository/variantrepo"
	"github.com/ousiassllc/mam/backend/internal/service/audiosettings"
)

// Errors of the use case.
var (
	ErrNotFound = errors.New("variantsvc: not found")
	// ErrUnavailable: no Reasoning LLM or no generation is configured.
	ErrUnavailable = errors.New("variantsvc: not available")
)

// Refusal is a request that cannot be carried out in the state things are in; Message tells the user why.
type Refusal struct {
	Message string
	// Invalid marks a wrong input (otherwise a conflict with the current state).
	Invalid bool
}

func (e *Refusal) Error() string { return e.Message }

func conflict(format string, args ...any) error {
	return &Refusal{Message: fmt.Sprintf(format, args...)}
}

func invalid(format string, args ...any) error {
	return &Refusal{Message: fmt.Sprintf(format, args...), Invalid: true}
}

// Deps are the collaborators of a Service.
type Deps struct {
	DB *repository.DB
	// LLM proposes the patterns; nil: proposing is unavailable.
	LLM llm.Completer
	// Gate is the automatic start of the generation: its plan prices the variants. Nil or off: nothing can be generated.
	Gate *genstage.Gate
	// Audio approximates the paid audio of a variant Project's video. Nil: no audio is produced.
	Audio func(ctx context.Context, projectID string, v audiosettings.Video) (float64, error)
	// Kick lets the AUTO pipeline look at a Project.
	Kick func(ctx context.Context, projectID string)
	// Planning reports whether the plan job of a Project is queued or running, so that a planning that failed is shown as stopped.
	// Nil: a Project without a plan is always being planned.
	Planning func(projectID string) bool
	// Announce posts a note to the thread of a Project. Nil: none.
	Announce func(ctx context.Context, projectID, text string) error
	// Export writes the finished video of a READY Project with the Brief's options; Busy is its error when another stage holds the Project.
	Export func(ctx context.Context, projectID string) error
	Busy   error
	// Media and Previews make the thumbnails of the videos; AssetsDir holds the files.
	Media     *media.Tools
	Previews  *previewcache.Cache
	AssetsDir string
	Logger    *slog.Logger
}

// Service is the use case of the plan variants.
type Service struct {
	d        Deps
	repo     *variantrepo.Repository
	projects *repository.ProjectRepository
	plans    *repository.PlanRepository
	brands   *repository.BrandRepository
	gens     *repository.GenerationRepository
	editors  *repository.EditorRepository
	policies *repository.PolicyRepository
	jobs     *repository.JobRepository
	launches *genapprovalrepo.Repository
	// budgets holds a *sync.Mutex per source Project ID, see lockBudget.
	budgets sync.Map
}

// New returns a Service.
func New(d Deps) *Service {
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		d: d, repo: variantrepo.New(d.DB), projects: repository.NewProjectRepository(d.DB), plans: repository.NewPlanRepository(d.DB),
		brands: repository.NewBrandRepository(d.DB), gens: repository.NewGenerationRepository(d.DB), editors: repository.NewEditorRepository(d.DB),
		policies: repository.NewPolicyRepository(d.DB), jobs: repository.NewJobRepository(d.DB), launches: genapprovalrepo.New(d.DB),
	}
}

func (s *Service) project(ctx context.Context, id string) (domain.Project, error) {
	p, err := s.projects.Get(ctx, id)
	return p, notFound(err)
}

func notFound(err error) error {
	if errors.Is(err, repository.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// builder is the plan builder of the gate.
func (s *Service) builder() (genplan.Builder, error) {
	if !s.d.Gate.On() {
		return genplan.Builder{}, ErrUnavailable
	}
	return s.d.Gate.PlanBuilder(), nil
}

// Proposal is the answer of Propose: the view and how many proposals were thrown away.
type Proposal struct {
	View
	Rejected int `json:"rejected,omitempty"`
}

// Propose makes count patterns (0: variantrepo.DefaultCount) of the Project's Brief, all under its Brand constraints, and stores them as
// its newest set. Nothing is generated. While a Project has a set and no Scene of its own, its AUTO pipeline does not plan by itself.
func (s *Service) Propose(ctx context.Context, projectID string, count int) (Proposal, error) {
	if count == 0 {
		count = variantrepo.DefaultCount
	}
	if count < variantrepo.MinCount || count > variantrepo.MaxCount {
		return Proposal{}, invalid("案の数は %d〜%d で指定してください", variantrepo.MinCount, variantrepo.MaxCount)
	}
	p, err := s.project(ctx, projectID)
	if err != nil {
		return Proposal{}, err
	}
	if _, _, err := s.repo.ByChild(ctx, projectID); err == nil {
		return Proposal{}, conflict("この Project は複数案の 1 つです。元の Project で提案してください")
	} else if !errors.Is(err, repository.ErrNotFound) {
		return Proposal{}, err
	}
	brief, err := s.projects.GetBrief(ctx, projectID)
	if err != nil {
		return Proposal{}, notFound(err)
	}
	if brief.Subject == "" && brief.AdditionalInstruction == "" {
		return Proposal{}, conflict("Brief の Subject（主人公・題材）が決まっていません。Brief を入力してから提案してください")
	}
	if s.d.LLM == nil {
		return Proposal{}, ErrUnavailable
	}
	brand, err := s.brands.List(ctx, projectID)
	if err != nil {
		return Proposal{}, err
	}
	patterns, rejected, err := planning.NewVariantPlanner(s.d.LLM).Propose(ctx, planning.VariantInput{Brief: brief, Template: p.ProductionTemplate, Brand: brand, Count: count})
	if errors.Is(err, planning.ErrInvalidPlan) {
		s.d.Logger.Warn("the proposed patterns are not usable", "project_id", projectID, "rejected", rejected, "err", err)
		return Proposal{}, conflict("使える案が %d 件に届きませんでした（Brand の禁止表現に当たる・切り口が重なる案などを %d 件除外）。もう一度提案するか、Brief や禁止表現を見直してください", variantrepo.MinCount, rejected)
	}
	if err != nil {
		return Proposal{}, err
	}
	if _, err := s.repo.CreateSet(ctx, projectID, patterns); err != nil {
		return Proposal{}, err
	}
	s.announce(ctx, projectID, fmt.Sprintf("切り口の違う案を %d 件作りました。「複数案」で比べて、生成する案を選んでください（選ぶまで、この Project の自動の計画は止まります）。", len(patterns)))
	view, err := s.View(ctx, projectID)
	return Proposal{View: view, Rejected: rejected}, err
}

// Generate makes a Project for each chosen pattern of the newest set (none named: every one) and starts its planning. The generation
// itself starts when its estimate is free or has been confirmed. With export the chosen patterns form a submission set: each is
// exported by itself once its Project is READY. A pattern that was chosen before is only looked at again (a planning that failed is
// retried); the others are not touched.
func (s *Service) Generate(ctx context.Context, projectID string, variantIDs []string, export bool) (View, error) {
	source, err := s.project(ctx, projectID)
	if err != nil {
		return View{}, err
	}
	if _, err := s.builder(); err != nil || s.d.Kick == nil {
		return View{}, ErrUnavailable
	}
	chosen, err := s.chosen(ctx, projectID, variantIDs)
	if err != nil {
		return View{}, err
	}
	for _, v := range chosen {
		notice := fmt.Sprintf("「%s」の案 %s（切り口: %s / フック: %s）を生成する Project です。脚本は案の内容で確定しています。", source.Name, v.Label(), v.Angle, v.Hook)
		childID, err := s.repo.CreateChild(ctx, v.ID, notice)
		if err != nil {
			return View{}, notFound(err)
		}
		if err := s.repo.SetAutoExport(ctx, v.ID, export || v.AutoExport); err != nil {
			return View{}, err
		}
		s.d.Kick(ctx, childID)
		if export || v.AutoExport {
			s.ExportReady(ctx, childID) // a pattern that is READY already has no job left to trigger it
		}
	}
	return s.View(ctx, projectID)
}

func (s *Service) announce(ctx context.Context, projectID, text string) {
	if s.d.Announce == nil {
		return
	}
	if err := s.d.Announce(ctx, projectID, text); err != nil {
		s.d.Logger.Error("post the variant notice failed", "project_id", projectID, "err", err)
	}
}

// chosen are the patterns of the newest set with the given IDs, all of them for none.
func (s *Service) chosen(ctx context.Context, projectID string, ids []string) ([]variantrepo.Variant, error) {
	set, err := s.repo.LatestSet(ctx, projectID)
	if errors.Is(err, repository.ErrNotFound) {
		return nil, conflict("案がまだありません。先に複数案を提案してください")
	}
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return set.Variants, nil
	}
	byID := make(map[string]variantrepo.Variant, len(set.Variants))
	for _, v := range set.Variants {
		byID[v.ID] = v
	}
	out := make([]variantrepo.Variant, 0, len(ids))
	for _, id := range ids {
		v, ok := byID[id]
		if !ok {
			return nil, invalid("最新の提案に無い案です: %s", id)
		}
		out = append(out, v)
	}
	return out, nil
}
