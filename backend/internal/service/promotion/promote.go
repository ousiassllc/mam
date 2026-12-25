package promotion

import (
	"context"
	"errors"
	"fmt"
	"math"

	"github.com/ousiassllc/mam/backend/internal/agent/generation"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/draftplan"
	"github.com/ousiassllc/mam/backend/internal/agent/generation/promote"
	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/localcfg/videoenhance"
	"github.com/ousiassllc/mam/backend/internal/apperr"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/draft"
)

// upscaleShortSide is what an upscale makes of a draft whose model has no higher resolution.
const upscaleShortSide = 1080

// plan is a way to promote a draft Take: the job it queues, and what the user is told of it.
type plan struct {
	job    promote.Job
	choice draft.Choice
}

func (p *plan) refuse(reason string) { p.choice.Available, p.choice.Reason = false, reason }

// regenerate is the plan of making the draft Take again with its model at the full resolution.
func (s *Service) regenerate(ctx context.Context, q domain.QualityPolicy, d draftTake) (plan, error) {
	cfg := s.Adapter.Config()
	model := domain.ModelName(d.info.ModelName)
	full := draftplan.Full(cfg, q, model)
	p := plan{job: s.job(d, draft.MethodRegenerate), choice: draft.Choice{Available: true, Resolution: full.Resolution, Cost: draftplan.USD(cfg, full, d.info.DurationSeconds)}}
	p.job.Target = full
	switch {
	case d.record.Kind == domain.PartialTakeKind:
		p.refuse("合成した Take は再生成すると合成した内容が失われます。アップスケールで仕上げてください")
	case domain.ResolutionHeight(full.Resolution) <= domain.ResolutionHeight(d.info.Resolution):
		p.refuse("このモデルにはドラフトより高い解像度がありません。アップスケールで仕上げてください")
	case s.Adapter.Unavailable(model) != "":
		p.refuse("このモデルは今は使えません（" + s.Adapter.Unavailable(model) + "）")
	}
	var err error
	p.choice.Time, err = s.took(ctx, model, full.Resolution, "")
	return p, err
}

// upscale is the plan of upscaling the draft Take with the local workflow: to the full resolution of its model, or to 1080p (twice the
// sides at most above that) when the model has none above the draft's.
func (s *Service) upscale(ctx context.Context, q domain.QualityPolicy, d draftTake) (plan, error) {
	model := domain.ModelName(d.info.ModelName)
	low := domain.ResolutionHeight(d.info.Resolution)
	resolution := draftplan.Full(s.Adapter.Config(), q, model).Resolution
	height := domain.ResolutionHeight(resolution)
	if height <= low {
		height = upscaleShortSide
		if height <= low {
			height = low * 2
		}
		resolution = fmt.Sprintf("%dp", height)
	}
	p := plan{job: s.job(d, draft.MethodUpscale), choice: draft.Choice{Available: true, Resolution: resolution, Cost: "API 費用なし（この PC で実行）"}}
	p.job.Target.Model, p.job.Target.Resolution = model, resolution
	p.job.Upscaler = promote.Enhancer(s.Adapter, videoenhance.Upscale)
	lm, _, ok := s.Adapter.Config().LocalModel(p.job.Upscaler)
	switch {
	case !ok:
		p.refuse("アップスケール用のモデル（SeedVR2）が使えません。モデルマネージャーで入れて ComfyUI を起動するか、再生成で仕上げてください")
	case low == 0:
		p.refuse("ドラフトの解像度が分からないため、拡大する倍率を決められません")
	default:
		p.job.Scale = float64(height) / float64(low)
		if limit := lm.Workflow.VideoEnhance.MaxOutputPixels; limit > 0 {
			p.job.Scale = min(p.job.Scale, math.Sqrt(float64(limit)/(float64(low*low)*aspect(d.record.AspectRatio))))
		}
		if p.job.Scale <= 1 {
			p.refuse("アップスケールのモデルが出力できる大きさを超えるため、大きくできません")
			break
		}
		// The workflow's output limit can leave it below the wanted size: the Take records what it gets.
		resolution = fmt.Sprintf("%dp", int(math.Round(float64(low)*p.job.Scale)))
		p.job.Target.Resolution, p.choice.Resolution = resolution, resolution
	}
	var err error
	p.choice.Time, err = s.took(ctx, model, resolution, draft.MethodUpscale)
	return p, err
}

// interpolator is the choice of adding frames after the upscale, with the workflow that does it.
func (s *Service) interpolator() (domain.ModelName, draft.Choice) {
	id := promote.Enhancer(s.Adapter, videoenhance.Interpolate)
	switch {
	case id == "":
		return "", draft.Choice{Reason: "フレーム補間用のモデル（RIFE）が使えません。モデルマネージャーで入れて ComfyUI を起動してください"}
	case !s.CanProbe:
		return "", draft.Choice{Reason: "フレーム補間には ffmpeg が必要です"}
	}
	return id, draft.Choice{Available: true}
}

// job is what a promotion of the draft Take keeps of it.
func (s *Service) job(d draftTake, method draft.Method) promote.Job {
	return promote.Job{
		TakeID: d.info.ID, Method: method, PromptVersionID: d.info.PromptVersionID, Model: domain.ModelName(d.info.ModelName),
		Lineage: d.record.TakeLineage, Seconds: d.info.DurationSeconds, SourcePath: d.info.FilePath,
	}
}

func (s *Service) choices(ctx context.Context, q domain.QualityPolicy, d draftTake, v *draft.TakeOption) error {
	again, err := s.regenerate(ctx, q, d)
	if err != nil {
		return err
	}
	larger, err := s.upscale(ctx, q, d)
	if err != nil {
		return err
	}
	_, smoother := s.interpolator()
	v.Regenerate, v.Upscale, v.Interpolate = &again.choice, &larger.choice, &smoother
	return nil
}

// Request is a promotion.
type Request struct {
	// TakeID is the draft Take; with "" the recommended one of ShotID.
	ShotID, TakeID string
	Method         draft.Method
	Interpolate    bool // add frames after an upscale
}

// Promote queues the promotion of a draft Take as a job of its Shot.
func (s *Service) Promote(ctx context.Context, r Request) (domain.Job, error) {
	if s.Adapter == nil || s.Starter == nil {
		return domain.Job{}, refused(apperr.CodeUnavailable, "生成が設定されていないため、仕上げられません")
	}
	if r.Method != draft.MethodRegenerate && r.Method != draft.MethodUpscale {
		return domain.Job{}, refused(apperr.CodeInvalidInput, "仕上げ方は regenerate（再生成）か upscale（アップスケール）を指定してください")
	}
	shotID := r.ShotID
	if r.TakeID != "" {
		d, err := s.Takes.Get(ctx, r.TakeID)
		if err != nil {
			return domain.Job{}, missing(err, "Take")
		}
		if shotID != "" && shotID != d.ShotID {
			return domain.Job{}, refused(apperr.CodeNotFound, "Take が見つかりません")
		}
		shotID = d.ShotID
	}
	ref, err := s.Shots.GetShot(ctx, shotID)
	if err != nil {
		return domain.Job{}, missing(err, "Shot")
	}
	policy, err := s.Policies.Get(ctx, ref.ProjectID)
	if err != nil {
		return domain.Job{}, err
	}
	d, err := s.draft(ctx, shotID, r.TakeID)
	if err != nil {
		return domain.Job{}, err
	}
	p, err := s.planOf(ctx, policy.Quality, d, r)
	if err != nil {
		return domain.Job{}, err
	}
	if p.Method == draft.MethodRegenerate {
		budget, err := s.Shots.Budget(ctx, ref.ProjectID, shotID)
		if err != nil {
			return domain.Job{}, err
		}
		if s.Adapter.Config().VideoCost(p.Target, p.Seconds) > budget.Remaining() {
			return domain.Job{}, refused(apperr.CodeBudget, "予算上限を超えるため、再生成で仕上げられません")
		}
	}
	job, err := s.Starter.Promote(ctx, shotID, p)
	if errors.Is(err, generation.ErrShotBusy) {
		return domain.Job{}, refused(apperr.CodeConflict, "この Shot は生成中です。終わってから仕上げてください")
	}
	return job, err
}

// draft is the draft Take takeID of the Shot, or the recommended one for "".
func (s *Service) draft(ctx context.Context, shotID, takeID string) (draftTake, error) {
	takes, records, err := s.takes(ctx, shotID)
	if err != nil {
		return draftTake{}, err
	}
	if takeID == "" {
		if takeID = recommended(takes, records); takeID == "" {
			return draftTake{}, refused(apperr.CodeInvalidInput, "仕上げるドラフト Take がありません。Take を選ぶか、Judge の評価を待ってください")
		}
	}
	for _, t := range takes {
		if t.ID != takeID {
			continue
		}
		switch {
		case records[t.ID].Stage != draft.StageDraft:
			return draftTake{}, refused(apperr.CodeInvalidInput, "この Take はドラフトではありません")
		case !t.Usable():
			return draftTake{}, refused(apperr.CodeInvalidInput, "除外した Take や、ファイルをアーカイブした Take は仕上げられません")
		}
		return draftTake{t, records[t.ID]}, nil
	}
	return draftTake{}, refused(apperr.CodeNotFound, "Take が見つかりません")
}

// planOf is the job of the request, refused when the method cannot be used.
func (s *Service) planOf(ctx context.Context, q domain.QualityPolicy, d draftTake, r Request) (promote.Job, error) {
	var (
		p   plan
		err error
	)
	if r.Method == draft.MethodUpscale {
		p, err = s.upscale(ctx, q, d)
	} else {
		p, err = s.regenerate(ctx, q, d)
	}
	switch {
	case err != nil:
		return promote.Job{}, err
	case !p.choice.Available:
		return promote.Job{}, refused(apperr.CodeUnavailable, "%s", p.choice.Reason)
	}
	if r.Method == draft.MethodUpscale {
		if r.Interpolate {
			id, choice := s.interpolator()
			if !choice.Available {
				return promote.Job{}, refused(apperr.CodeUnavailable, "%s", choice.Reason)
			}
			p.job.Interpolator = id
		}
		return p.job, nil
	}
	p.job.Spec, err = s.repo.Spec(ctx, d.info.PromptVersionID)
	return p.job, missing(err, "Take の元の Shot Spec")
}
