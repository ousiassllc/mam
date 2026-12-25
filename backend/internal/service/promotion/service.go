// Package promotion is draft generation as the user sees it (Issue #1305): the setting of a Project, what each draft Take of a Shot can be
// promoted by and at what estimated time and cost, and the promotion itself. The screens and the MCP tools both use it.
package promotion

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/draftplan"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/promote"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/draftrepo"
)

// Starter queues a promotion as a job of the Shot. *generation.Orchestrator implements it.
type Starter interface {
	Promote(ctx context.Context, shotID string, j promote.Job) (domain.Job, error)
}

// Deps are the collaborators of a Service.
type Deps struct {
	DB       *repository.DB
	Takes    *repository.TakeRepository
	Shots    *repository.GenerationRepository
	Policies *repository.PolicyRepository
	// Adapter and Starter are nil when generation is not configured: the setting can be changed, but nothing is promoted.
	Adapter *modeladapter.Adapter
	Starter Starter
	// CanProbe is whether ffprobe is there: the interpolation needs the frame rate of the video.
	CanProbe bool
	// Announce records a change of the setting in the thread of the Project.
	Announce func(ctx context.Context, projectID, content string)
}

// Service is draft generation and promotion.
type Service struct {
	Deps
	repo *draftrepo.Repository
}

// New returns a Service.
func New(d Deps) *Service { return &Service{Deps: d, repo: draftrepo.New(d.DB)} }

func refused(code apperr.Code, format string, args ...any) error {
	return apperr.New(code).WithCause(fmt.Sprintf(format, args...))
}

// missing turns "no such row" into the common error.
func missing(err error, what string) error {
	if errors.Is(err, repository.ErrNotFound) {
		return refused(apperr.CodeNotFound, "%sが見つかりません", what)
	}
	return err
}

// Setting returns draft generation of the Project.
func (s *Service) Setting(ctx context.Context, projectID string) (draft.Setting, error) {
	p, err := s.Policies.Get(ctx, projectID)
	if err != nil {
		return draft.Setting{}, missing(err, "プロジェクト")
	}
	out := draft.Setting{ProjectID: projectID, Enabled: p.Draft}
	if s.Adapter == nil {
		return out, nil
	}
	cfg := s.Adapter.Config()
	full := cfg.Policies[p.Quality].Primary
	low := draftplan.Low(cfg, full)
	est := draft.Estimate{Model: string(full.Model)}
	for _, x := range []struct {
		choice *draft.Choice
		target modeladapter.VideoTarget
	}{{&est.Draft, low}, {&est.Full, full}} {
		took, err := s.took(ctx, x.target.Model, x.target.Resolution, "")
		if err != nil {
			return draft.Setting{}, err
		}
		*x.choice = draft.Choice{Available: true, Resolution: x.target.Resolution, Cost: draftplan.USD(cfg, x.target, draft.EstimateSeconds), Time: took}
	}
	out.Estimate = &est
	return out, nil
}

// SetEnabled turns draft generation of the Project on or off.
func (s *Service) SetEnabled(ctx context.Context, projectID string, on bool) (draft.Setting, error) {
	if err := s.repo.SetEnabled(ctx, projectID, on); err != nil {
		return draft.Setting{}, missing(err, "プロジェクト")
	}
	text := "ドラフト生成をオフにしました。次の生成は、Quality Policy の解像度で作ります。"
	if on {
		text = "ドラフト生成をオンにしました。次の生成は低解像度のドラフトで作り、選んだ Take だけを Take 比較から仕上げます。"
	}
	s.Announce(ctx, projectID, text)
	return s.Setting(ctx, projectID)
}

// took is the estimate of the time of a video, from the Takes made before ("不明" without any).
func (s *Service) took(ctx context.Context, model domain.ModelName, resolution string, method draft.Method) (string, error) {
	past, err := s.repo.Seconds(ctx, model, resolution, method)
	if err != nil || len(past) == 0 {
		return "不明", err
	}
	slices.Sort(past)
	n := int(math.Round(past[len(past)/2]))
	if n < 60 {
		return "約 " + strconv.Itoa(max(n, 1)) + " 秒", nil
	}
	return fmt.Sprintf("約 %d 分 %d 秒", n/60, n%60), nil
}

// aspect is the long side over the short side of "9:16" (16:9 when it cannot be read).
func aspect(ratio string) float64 {
	a, b, _ := strings.Cut(ratio, ":")
	x, errX := strconv.ParseFloat(a, 64)
	y, errY := strconv.ParseFloat(b, 64)
	if errX != nil || errY != nil || x <= 0 || y <= 0 {
		return 16.0 / 9
	}
	return max(x, y) / min(x, y)
}

var _ Starter = (*generation.Orchestrator)(nil)
