// Package promotion holds the MCP tools of draft generation (Issue #1305): the setting of a Project, the stages and estimates of the Takes of
// a Shot, and the promotion of a draft Take.
package promotion

import (
	"context"

	"github.com/ousiassllc/mam/backend/internal/domain/draft"
	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/jobs"
	"github.com/ousiassllc/mam/backend/internal/service"
	promotionsvc "github.com/ousiassllc/mam/backend/internal/service/promotion"
)

// Register adds the tools of this package.
func Register(r *mcpkit.Registrar, svc *service.Services) {
	h := handlers{svc: svc.Drafts, r: r}
	mcpkit.Read(r, "get_draft_generation",
		"ドラフト生成（低解像度で候補を作り、選んだ Take だけを仕上げる）の設定と、1 本あたりの時間・費用の見積り / The draft generation setting of a Project with its estimates.",
		h.setting)
	mcpkit.Write(r, "set_draft_generation",
		"ドラフト生成を使うかをプロジェクトごとに切り替える（既定はオフ）。次の生成から効く / Turn draft generation of a Project on or off.",
		h.setEnabled, mcpkit.Idempotent())
	mcpkit.Read(r, "list_take_promotions",
		"Shot の Take がドラフトか本番か、仕上げ元、ドラフトごとの仕上げ方（再生成・アップスケール・フレーム補間）の可否と時間・費用の見積り。promote_take の前に呼んで利用者に見せる / The stages of a Shot's Takes and the ways to promote its drafts, with estimates.",
		h.shot)
	mcpkit.Write(r, "promote_take",
		"選んだドラフト Take だけを仕上げる（regenerate=同じモデルで高解像度に作り直す。費用がかかる / upscale=ローカルの SeedVR2 で拡大）。take_id を省くと Shot の採用中のドラフト、無ければ Judge の最良のドラフト。仕上げた Take は採用になる / Promote a draft Take (job; get_job).",
		h.promote)
}

type handlers struct {
	svc *promotionsvc.Service
	r   *mcpkit.Registrar
}

// ProjectInput names the Project.
type ProjectInput struct {
	ProjectID string `json:"project_id"`
}

// ShotInput names the Shot.
type ShotInput struct {
	ShotID string `json:"shot_id"`
}

// SetInput is the setting to save.
type SetInput struct {
	ProjectID string `json:"project_id"`
	Enabled   bool   `json:"enabled"`
}

// PromoteInput is the promotion to start.
type PromoteInput struct {
	ShotID      string `json:"shot_id"`
	TakeID      string `json:"take_id,omitempty" jsonschema:"仕上げるドラフト Take。省略で採用中のドラフト、無ければ Judge の最良のドラフト"`
	Method      string `json:"method" jsonschema:"regenerate or upscale"`
	Interpolate bool   `json:"interpolate,omitempty" jsonschema:"upscale のあと RIFE でフレームを 2 倍にする"`
}

func (h handlers) setting(ctx context.Context, in ProjectInput) (draft.Setting, error) {
	return h.svc.Setting(ctx, in.ProjectID)
}

func (h handlers) setEnabled(ctx context.Context, in SetInput) (draft.Setting, error) {
	return h.svc.SetEnabled(ctx, in.ProjectID, in.Enabled)
}

func (h handlers) shot(ctx context.Context, in ShotInput) (draft.ShotTakes, error) {
	return h.svc.Shot(ctx, in.ShotID)
}

func (h handlers) promote(ctx context.Context, in PromoteInput) (mcpkit.JobRef, error) {
	return h.r.Jobs.Run(ctx, jobs.KindGenerateShot, in.ShotID, func(ctx context.Context) (string, error) {
		job, err := h.svc.Promote(ctx, promotionsvc.Request{ShotID: in.ShotID, TakeID: in.TakeID, Method: draft.Method(in.Method), Interpolate: in.Interpolate})
		return job.ID, err
	})
}
