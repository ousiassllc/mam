// Package variants holds the MCP tools of the plan variants (Issue #1302, spec/spec.md §16.1): propose differently angled Concept /
// Script patterns of a Brief, compare them, generate the chosen ones after their combined estimate and export the submission set. They
// are the screen's "複数案" page: both call variantsvc.Service, so a refusal is the same sentence.
package variants

import (
	"context"
	"errors"

	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/service"
	"github.com/ousiassllc/mam/backend/internal/service/variantsvc"
)

// KindSubmission is the download kind of the ZIP of a submission set; the resource id is the Project ID.
const KindSubmission = "variant_submission"

type handlers struct {
	svc   *variantsvc.Service
	files *mcpkit.Files
}

// Register adds the tools of this package.
func Register(r *mcpkit.Registrar, svc *service.Services) {
	h := handlers{svc: svc.Variants, files: r.Files}
	r.Files.RegisterDownload(KindSubmission, h.submissionFile)
	mcpkit.Write(r, "propose_variants",
		"1 つの Brief・素材・Brand 制約から、切り口とフックと構成が違う企画案（Concept / Script）を count 件（省くと 3、2〜5）まとめて提案して保存する。生成は始まらない。Brand の禁止表現に当たる案は除く（件数は rejected）。提案すると、まだ Scene の無い元の Project の AUTO の自動進行は止まる / Propose differently angled patterns of one Brief.",
		h.propose)
	mcpkit.Read(r, "list_variants",
		"最新の提案の案を並べて返す（切り口・フック・構成意図・Concept・脚本と、phase・進み具合・順番待ち・書き出し）/ List the patterns side by side with their state.",
		h.list)
	mcpkit.Write(r, "generate_variants",
		"案を選んで生成する。variant_ids を省くと全案。案ごとに別の Project を作って Scene / Shot を計画し、費用がかかる（単価不明を含む）ときは get_variant_estimate → confirm_variant_estimate のあとで生成が始まる。ローカルだけならそのまま始まり GPU は 1 件ずつ使う。export=true は提出セット（各案は READY になると自動で書き出す）。選ばなかった案は何も作らない / Generate the chosen patterns.",
		h.generate)
	mcpkit.Read(r, "get_variant_estimate",
		"確認を待っている案（以前の提案の案も含む）の合計見積もり（Reference Pack と全 Take の最大額と、有料の音声の概算）と予算上限との照合。variant_ids で合計に含める案を選ぶ（省くと全部）。計画に失敗した案は含まない。ready=false の間は計画中の案がある / Combined estimate of the chosen patterns.",
		h.estimate)
	mcpkit.Write(r, "confirm_variant_estimate",
		"get_variant_estimate の token と同じ variant_ids を渡して有料の生成を始める。見積もりが変わっていた・計画中の案がある・予算上限を超えるときは conflict。利用者に total_usd と unknown を伝えて同意を得てから呼ぶこと / Confirm the estimate and start the paid generation.",
		h.confirm)
	mcpkit.Read(r, "export_variant_submission",
		"提出セットの ZIP のダウンロード URL を発行する（15 分有効）。ZIP は案ごとの A/video.*・A/thumbnail.jpg・A/memo.md（切り口とフックの説明）と patterns.csv（UTF-8 BOM つき）。書き出し済みの動画が無い案は skipped / Download URL of the submission ZIP.",
		h.export)
}

// ProjectInput names the source Project.
type ProjectInput struct {
	ProjectID string `json:"project_id"`
}

// ProposeInput is what to propose.
type ProposeInput struct {
	ProjectID string `json:"project_id"`
	Count     int    `json:"count,omitempty" jsonschema:"案の数（2〜5。省くと 3）"`
}

// GenerateInput is which patterns to generate.
type GenerateInput struct {
	ProjectID  string   `json:"project_id"`
	VariantIDs []string `json:"variant_ids,omitempty" jsonschema:"生成する案の variant_id。省くと全案"`
	Export     bool     `json:"export,omitempty" jsonschema:"true で提出セット（READY になった案を自動で書き出す）"`
}

// EstimateInput is which waiting patterns to estimate.
type EstimateInput struct {
	ProjectID  string   `json:"project_id"`
	VariantIDs []string `json:"variant_ids,omitempty" jsonschema:"合計に含める案の variant_id。省くと確認を待つ全案"`
}

// ConfirmInput is the estimate being confirmed.
type ConfirmInput struct {
	ProjectID  string   `json:"project_id"`
	VariantIDs []string `json:"variant_ids,omitempty" jsonschema:"get_variant_estimate に渡したものと同じ variant_id"`
	Token      string   `json:"token" jsonschema:"get_variant_estimate が返した token"`
}

// ExportOutput is the download of the submission set.
type ExportOutput struct {
	mcpkit.Link
	Items   []variantsvc.SubmissionItem `json:"items"`
	Skipped []string                    `json:"skipped,omitempty" jsonschema:"書き出し済みの動画が無くて入らなかった案"`
}

func (h handlers) propose(ctx context.Context, in ProposeInput) (variantsvc.Proposal, error) {
	out, err := h.svc.Propose(ctx, in.ProjectID, in.Count)
	return out, serviceError(err)
}

func (h handlers) list(ctx context.Context, in ProjectInput) (variantsvc.View, error) {
	out, err := h.svc.View(ctx, in.ProjectID)
	return out, serviceError(err)
}

func (h handlers) generate(ctx context.Context, in GenerateInput) (variantsvc.View, error) {
	out, err := h.svc.Generate(ctx, in.ProjectID, in.VariantIDs, in.Export)
	return out, serviceError(err)
}

func (h handlers) estimate(ctx context.Context, in EstimateInput) (variantsvc.Estimate, error) {
	out, err := h.svc.Estimate(ctx, in.ProjectID, in.VariantIDs)
	return out, serviceError(err)
}

func (h handlers) confirm(ctx context.Context, in ConfirmInput) (variantsvc.View, error) {
	out, err := h.svc.Confirm(ctx, in.ProjectID, in.VariantIDs, in.Token)
	return out, serviceError(err)
}

func (h handlers) export(ctx context.Context, in ProjectInput) (ExportOutput, error) {
	z, err := h.svc.Submission(ctx, in.ProjectID)
	if err != nil {
		return ExportOutput{}, serviceError(err)
	}
	link, err := h.files.DownloadURL(ctx, KindSubmission, in.ProjectID)
	if err != nil {
		return ExportOutput{}, err
	}
	return ExportOutput{Link: link, Items: z.Items, Skipped: z.Skipped}, nil
}

func (h handlers) submissionFile(ctx context.Context, id string) (mcpkit.DownloadFile, error) {
	z, err := h.svc.Submission(ctx, id)
	if err != nil {
		return mcpkit.DownloadFile{}, serviceError(err)
	}
	return mcpkit.DownloadFile{Name: z.Name, ContentType: variantsvc.ContentType, Write: z.Write}, nil
}

// serviceError turns a refusal of variantsvc into the error of package service the tools report.
func serviceError(err error) error {
	var refusal *variantsvc.Refusal
	switch {
	case err == nil:
		return nil
	case errors.Is(err, variantsvc.ErrNotFound):
		return service.ErrNotFound
	case errors.Is(err, variantsvc.ErrUnavailable):
		return service.ErrUnavailable
	case errors.As(err, &refusal) && refusal.Invalid:
		return &service.ValidationError{Message: refusal.Message}
	case errors.As(err, &refusal):
		return &service.ConflictError{Message: refusal.Message}
	}
	return err
}
