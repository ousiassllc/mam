package service

import (
	"context"
	"time"

	"github.com/ousiassllc/mam/backend/internal/repository"
	"github.com/ousiassllc/mam/backend/internal/repository/bundle"
	"github.com/ousiassllc/mam/backend/internal/repository/review"
	"github.com/ousiassllc/mam/backend/internal/service/framesvc"
	"github.com/ousiassllc/mam/backend/internal/service/healthsvc"
	"github.com/ousiassllc/mam/backend/internal/service/mainwait"
	"github.com/ousiassllc/mam/backend/internal/service/promotion"
	"github.com/ousiassllc/mam/backend/internal/service/shotaudiosvc"
	"github.com/ousiassllc/mam/backend/internal/service/stylesvc"
	"github.com/ousiassllc/mam/backend/internal/service/suppliedphotos"
)

// services assembles the DI root from what was wired.
func (w *wiring) services() *Services {
	c, d := w.c, w.deps
	return &Services{
		Health:      healthsvc.New(d.DB),
		Credentials: NewCredentialService(d.Credentials),
		Projects:    &ProjectService{c},
		Chat:        w.chat,
		Plans:       &PlanService{c, mainwait.Reader{Plans: c.plans, References: c.references, World: w.r.world, Gate: w.gate, Held: w.variants.Hold}},
		Generation:  w.generations,
		World:       w.worlds,
		Director:    w.director,
		Policy:      w.policyService(),
		Styles:      stylesvc.New(d.DB, w.policyService().announce),
		Supplied:    suppliedphotos.New(d.DB, w.policyService().announce),
		Features:    w.features(),
		Drafts:      w.drafts(),
		Judge:       w.judges,
		Repair:      w.repairs,
		Continue:    w.continues,
		Reference:   &ReferenceService{core: c, Frames: framesvc.New(d.DB, w.r.gens, c.references)},
		Trace:       &TraceService{traces: repository.NewTraceRepository(d.DB)},
		Versions:    &VersionService{core: c, versions: w.r.versions, director: w.director, world: w.worlds},
		Bundle:      &BundleService{core: c, bundles: bundle.New(d.DB), freeBytes: d.FreeBytes},
		Series:      &SeriesService{core: c, series: w.r.series},
		Takes:       w.takes,
		Notes:       w.notes,
		Branch:      w.branch,
		Editor:      w.editors,
		Brand:       &BrandService{core: c, brands: w.r.brands},
		Review:      &ReviewService{core: c, reviews: review.New(d.DB), editors: w.editors.editors, chatSvc: w.chat, now: time.Now},
		Analytics:   &AnalyticsService{c},
		VoiceRef:    w.voiceRef,
		Variants:    w.variants,
		ShotAudio:   shotaudiosvc.New(shotaudiosvc.Deps{DB: d.DB, Shots: w.r.gens, Assets: c.assets, AssetsDir: d.AssetsDir, Record: c.recordIntervention, MaxSeconds: shotaudiosvc.SecondsOf(d.Models)}),
	}
}

// drafts wires draft generation and promotion (#1305). Without generation the setting is still kept, but nothing is promoted.
func (w *wiring) drafts() *promotion.Service {
	d := promotion.Deps{
		DB: w.deps.DB, Takes: w.r.takes, Shots: w.r.gens, Policies: w.r.policies, CanProbe: w.deps.Media != nil,
		Announce: func(ctx context.Context, projectID, content string) {
			w.policyService().announce(ctx, projectID, content)
		},
	}
	if w.generations.gen != nil {
		d.Adapter, d.Starter = w.deps.Models, w.generations.gen
	}
	return promotion.New(d)
}
