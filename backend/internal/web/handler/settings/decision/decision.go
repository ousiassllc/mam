// Package decision holds the handlers of the "判断モデル" section of the settings screen.
package decision

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/ousiassllc/mam/backend/internal/service/decisionsettings"
	"github.com/ousiassllc/mam/backend/internal/web/handler/failure"
	"github.com/ousiassllc/mam/backend/internal/web/handler/settings/settingshttp"
	view "github.com/ousiassllc/mam/backend/internal/web/organisms/settings/decision"
	"github.com/ousiassllc/mam/backend/internal/web/paths"
)

var notes = map[decisionsettings.Role]string{
	"reference_gate":   "生成した参照・Keyframe・開始/終了フレームを支給写真と照合し、別物なら最大 2 回作り直して、それでも通らなければ支給写真を使います。",
	"asset_classifier": "支給画像を正面・生活シーン・ロゴに仕分け、Art Director と商品参照に渡します。",
	"repair_router":    "Repair の戦略を先に選びます。「参照の作り直し」も選べるようになります。",
}

var providerLabels = map[string]string{
	"typesafe": "TypeSafe（Jev）", "cloudflare": "Cloudflare Workers AI（Clef）", "openrouter": "OpenRouter（中継）",
	"local-systemone": "ローカル判断サーバー", "anthropic": "VLM: Anthropic", "openai": "VLM: OpenAI", "google": "VLM: Google",
	"chatgpt-subscription": "VLM: ChatGPT サブスク", "chatgpt-codex": "VLM: ChatGPT（Codex）", "local": "VLM: ローカル LLM",
}

var suggestions = []string{"@cf/cloudflare/clef-2", "jev-1.16.0", "jev-1.14.0", "typesafe/jev-1.16", "typesafe/jev-1.14.0", "clef-2"}

// SectionData is the saved assignment as the section shows it.
func SectionData(svc *decisionsettings.Service) view.Data {
	cfg, err := svc.Config()
	d := dataOf(cfg)
	if err != nil {
		d.Problem = "保存済みの設定ファイル（decision.json）を読み込めません。直すか削除してください"
	}
	return d
}

func dataOf(cfg decisionsettings.Config) view.Data {
	d := view.Data{Suggestions: suggestions, CloudflareAccountID: cfg.CloudflareAccountID, LocalBaseURL: cfg.LocalBaseURL}
	for _, p := range decisionsettings.Providers() {
		d.Providers = append(d.Providers, view.Choice{Value: p, Label: providerLabels[p]})
	}
	for _, r := range decisionsettings.Roles() {
		route := cfg.Roles[r]
		d.Rows = append(d.Rows, view.Row{
			Name: string(r), Label: r.Label(), Note: notes[r], Primary: view.Target(route.Primary), Fallback: view.Target(route.Fallback),
		})
	}
	return d
}

func formConfig(c *gin.Context) decisionsettings.Config {
	cfg := decisionsettings.Config{
		Roles: map[decisionsettings.Role]decisionsettings.Route{}, CloudflareAccountID: strings.TrimSpace(c.PostForm("cloudflare_account_id")),
		LocalBaseURL: strings.TrimRight(strings.TrimSpace(c.PostForm("local_base_url")), "/"),
	}
	target := func(prefix string) decisionsettings.Target {
		t := decisionsettings.Target{Provider: c.PostForm(prefix + ".provider"), Model: strings.TrimSpace(c.PostForm(prefix + ".model"))}
		if t.Provider == "" {
			return decisionsettings.Target{}
		}
		return t
	}
	for _, r := range decisionsettings.Roles() {
		route := decisionsettings.Route{Primary: target(string(r) + ".primary"), Fallback: target(string(r) + ".fallback")}
		if route.Primary.Set() || route.Fallback.Set() {
			cfg.Roles[r] = route
		}
	}
	return cfg
}

// Save stores the form (PUT paths.DecisionModels()) and answers with the section: 200 with a notice, 422 with the
// reason and what was typed (the file is then untouched).
func Save(svc *decisionsettings.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		typed := formConfig(c)
		err := svc.Update(func(cfg *decisionsettings.Config) { *cfg = typed })
		var invalid *decisionsettings.InvalidError
		status, d := http.StatusOK, dataOf(typed)
		switch {
		case err == nil:
			d.Notice = "保存しました。次の呼び出しからすぐ使われます"
		case errors.As(err, &invalid):
			status, d.Error = http.StatusUnprocessableEntity, invalid.Message
		default:
			_ = c.Error(err)
			status, d.Error = failure.Save(err)
		}
		settingshttp.Render(c, status, view.Section(d))
	}
}

// Register adds the save route of the section.
func Register(engine *gin.Engine, svc *decisionsettings.Service) {
	engine.PUT(paths.DecisionModels(), Save(svc))
}
