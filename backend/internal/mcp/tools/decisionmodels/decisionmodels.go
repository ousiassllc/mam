// Package decisionmodels holds the MCP tools of the decision model assignment (the section "判断モデル" of the settings screen).
package decisionmodels

import (
	"context"
	"errors"

	"github.com/ousiassllc/mam/backend/internal/mcp/mcpkit"
	"github.com/ousiassllc/mam/backend/internal/mcp/tools/settings"
	"github.com/ousiassllc/mam/backend/internal/service"

	"github.com/ousiassllc/mam/backend/internal/agent/decision"
	"github.com/ousiassllc/mam/backend/internal/service/decisionsettings"
)

type handlers struct{ r *mcpkit.Registrar }

type input struct{}

// Register adds the tools of this package.
func Register(r *mcpkit.Registrar, _ *service.Services) {
	h := handlers{r: r}
	mcpkit.Read(r, "get_decision_models",
		"判断モデル（参照の品質ゲート reference_gate・支給画像の仕分け asset_classifier・Repair の前段選別 repair_router）のロールごとの割り当て。primary が空のロールは使わない / The decision model of each role.",
		h.get)
	mcpkit.Write(r, "set_decision_models",
		"判断モデルの割り当て（ロールごとの主・代替のプロバイダーとモデル）と Cloudflare のアカウント ID・ローカル判断サーバーのアドレスを保存する。指定した項目だけ変わり、次の呼び出しからすぐ使われる。API キーは画面の「API キーとログイン」で設定する / Save the decision model of some roles.",
		h.set, mcpkit.Idempotent())
}

// DecisionTarget is one provider and model of a decision role.
type DecisionTarget struct {
	Provider string `json:"provider,omitempty" jsonschema:"typesafe / cloudflare / openrouter（中継）/ local-systemone / anthropic / openai / google / chatgpt-subscription / chatgpt-codex / local（VLM）"`
	Model    string `json:"model,omitempty" jsonschema:"プロバイダーのモデル名（例: jev-1.14.0、@cf/cloudflare/clef-2、typesafe/jev-1.16）"`
}

// DecisionRoute is the assignment of one role. An empty primary turns the role off.
type DecisionRoute struct {
	Role     string         `json:"role" jsonschema:"reference_gate / asset_classifier / repair_router"`
	Primary  DecisionTarget `json:"primary"`
	Fallback DecisionTarget `json:"fallback,omitzero"`
}

// DecisionModels is the saved decision model setting. No key is in it.
type DecisionModels struct {
	Roles               []DecisionRoute `json:"roles"`
	CloudflareAccountID string          `json:"cloudflare_account_id,omitempty"`
	LocalBaseURL        string          `json:"local_base_url,omitempty"`
}

// SetDecisionModelsInput changes the listed roles; an omitted account ID or address is kept.
type SetDecisionModelsInput struct {
	Roles               []DecisionRoute `json:"roles,omitempty" jsonschema:"変えるロールだけ。primary を空にするとそのロールは使わない"`
	CloudflareAccountID *string         `json:"cloudflare_account_id,omitempty" jsonschema:"Cloudflare のアカウント ID（32 桁の 16 進数）"`
	LocalBaseURL        *string         `json:"local_base_url,omitempty" jsonschema:"System One 互換のローカル判断サーバーのアドレス（/v1 は付けない）"`
}

func decisionModelsOf(cfg decision.Config) DecisionModels {
	out := DecisionModels{CloudflareAccountID: cfg.CloudflareAccountID, LocalBaseURL: cfg.LocalBaseURL}
	for _, r := range decision.Roles() {
		route := cfg.Roles[r]
		out.Roles = append(out.Roles, DecisionRoute{Role: string(r), Primary: DecisionTarget(route.Primary), Fallback: DecisionTarget(route.Fallback)})
	}
	return out
}

func (h handlers) get(_ context.Context, _ input) (DecisionModels, error) {
	svc := h.r.Settings.Decisions
	if svc == nil {
		return DecisionModels{}, settings.Unavailable("判断モデルの割り当て")
	}
	cfg, err := svc.Config()
	if err != nil {
		return DecisionModels{}, err
	}
	return decisionModelsOf(cfg), nil
}

func (h handlers) set(ctx context.Context, in SetDecisionModelsInput) (DecisionModels, error) {
	svc := h.r.Settings.Decisions
	if svc == nil {
		return DecisionModels{}, settings.Unavailable("判断モデルの割り当て")
	}
	err := svc.Update(func(cfg *decision.Config) {
		if cfg.Roles == nil {
			cfg.Roles = map[decision.Role]decision.Route{}
		}
		for _, r := range in.Roles {
			route := decision.Route{Primary: decision.Target(r.Primary), Fallback: decision.Target(r.Fallback)}
			if !route.Primary.Set() && !route.Fallback.Set() {
				delete(cfg.Roles, decision.Role(r.Role))
				continue
			}
			cfg.Roles[decision.Role(r.Role)] = route
		}
		if in.CloudflareAccountID != nil {
			cfg.CloudflareAccountID = *in.CloudflareAccountID
		}
		if in.LocalBaseURL != nil {
			cfg.LocalBaseURL = *in.LocalBaseURL
		}
	})
	var invalid *decisionsettings.InvalidError
	if errors.As(err, &invalid) {
		return DecisionModels{}, &service.ValidationError{Field: "roles", Message: invalid.Message}
	}
	if err != nil {
		return DecisionModels{}, err
	}
	return h.get(ctx, input{})
}
