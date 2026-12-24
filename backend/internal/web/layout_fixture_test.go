package web_test

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter/gptimage"
	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/modellicense"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/molecules/commercial"
	"github.com/ousiassllc/mam/backend/internal/web/molecules/modelcard"
	"github.com/ousiassllc/mam/backend/internal/web/molecules/modelpick"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/gentest"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/gentestgpt"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/modelmgr"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/modelmgr/mmcat"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/settings/llm"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/sidenav"
)

// updateFixturesEnv rewrites the layout fixtures instead of comparing with them.
const updateFixturesEnv = "MAM_UPDATE_FIXTURES"

// The wtest static/src/components/layout/layout.wtest.ts opens these files in a 375 px wide window with the real Tailwind
// CSS and checks that the page does not scroll sideways (#881, #882). The files are what the screens' components render, so
// the test measures the real markup, not a copy of it: when a component changes, this test fails until
// `MAM_UPDATE_FIXTURES=1 go test ./backend/internal/web -run TestLayoutFixtures` writes the new markup.
func TestLayoutFixtures_AreWhatTheComponentsRender(t *testing.T) {
	target := llm.Target{Provider: "anthropic", Model: "claude-sonnet-4-5-20250929"}
	fixtures := map[string]templ.Component{
		"layout-llm-section.html": llm.Section(llm.Data{
			Rows: []llm.Row{
				{Agent: "producer", Label: "Producer", Purpose: "企画の取りまとめ", Primary: target, Fallback: target, DefaultPrimary: target, DefaultFallback: target},
				{Agent: "director", Label: "Director", Purpose: "カットの演出", Primary: target, Fallback: llm.Target{Provider: "openai", Model: "gpt-5"}, DefaultPrimary: target, DefaultFallback: target},
			},
		}),
		// #915: the side menu of a Project's screen (the longest menu, a long Project name); the test puts the page beside it.
		"layout-sidenav.html": sidenav.Nav(sidenav.InProject(sidenav.Brief, domain.Project{ID: "p1", Name: "とても長い名前のプロジェクト、コーヒー店の三十秒の紹介動画"})),
		// #1315: the model manager's menu (two levels), which the test folds in a low window.
		"layout-sidenav-mm.html": sidenav.Nav(sidenav.InModelManager("", mmcat.All())),
		"layout-hf-import.html":  modelmgr.HFImportSection(modelmgr.HFImport{Kind: "text-to-image"}),
		// #906: the model cards of the generation test, in both modes (the long unit prices of the video models are what
		// pushes a card wide).
		"layout-gentest-image.html": gentest.ComposeForm(gentestCompose("image", []gentest.ModelChoice{
			{ID: "nano-banana", Label: "nano-banana", Source: "クラウド", Price: "$0.0336 / 枚", Features: "シード非対応（同じ入力を本数ぶん呼ぶ）", Selected: true, Answer: yesAnswer, Card: fixtureCard("nano-banana", "クラウド ・ $0.0336 / 枚", yesAnswer)},
			{ID: "nano-banana-lite", Label: "nano-banana-lite", Source: "クラウド", Price: "$0.0336 / 枚", Reason: "API キーが登録されていません（設定の「API キー」）", Answer: yesAnswer, Card: fixtureCard("nano-banana-lite", "クラウド ・ $0.0336 / 枚", yesAnswer)},
			{ID: "gpt-image-2", Label: "gpt-image-2", Source: "クラウド", Price: "$0.0530 / 枚", Answer: unknownAnswer, Card: fixtureCard("gpt-image-2", "クラウド ・ $0.0530 / 枚", unknownAnswer)},
		})),
		// #933: the input images of an image model that takes references: three thumbnails with their roles and strengths, the
		// options of the references, a LoRA, and a model that takes none (the notice).
		"layout-gentest-refs.html": gentest.ComposeForm(gentestRefsCompose()),
		// #1009: a video form with an image-to-video model (it needs a first frame), a text-to-video one, and two pictures that start as references.
		"layout-gentest-video-inputs.html": gentest.ComposeForm(gentestVideoInputsCompose()),
		"layout-gentest-video.html": gentest.ComposeForm(gentestCompose("video", []gentest.ModelChoice{
			{ID: "luma-ray-3.2", Label: "luma-ray-3.2", Source: "クラウド", Price: "1080p $0.2400 / 秒・360p $0.0120 / 秒・540p $0.0300 / 秒・720p $0.0600 / 秒", Selected: true, Answer: conditionalAnswer, Card: fixtureCard("luma-ray-3.2", "クラウド ・ 1080p $0.2400 / 秒・360p $0.0120 / 秒・540p $0.0300 / 秒・720p $0.0600 / 秒", conditionalAnswer)},
			{ID: "runway-gen-4.5", Label: "runway-gen-4.5", Source: "クラウド", Price: "720p $0.1200 / 秒", Answer: noAnswer, Card: fixtureCard("runway-gen-4.5", "クラウド ・ 720p $0.1200 / 秒", noAnswer)},
		})),
	}

	checkFixtures(t, fixtures)
}

// checkFixtures renders each component and compares it with its file in static/src/components/testdata (or writes it).
func checkFixtures(t *testing.T, fixtures map[string]templ.Component) {
	t.Helper()
	for name, c := range fixtures {
		t.Run(name, func(t *testing.T) {
			var sb strings.Builder
			require.NoError(t, c.Render(context.Background(), &sb))
			file := filepath.Join("..", "..", "..", "static", "src", "components", "testdata", name)
			if os.Getenv(updateFixturesEnv) != "" {
				require.NoError(t, os.WriteFile(file, []byte(sb.String()), 0o600)) // #nosec G306 -- a test fixture in the repository
				return
			}
			want, err := os.ReadFile(file) // #nosec G304 -- a fixed path inside the repository
			require.NoError(t, err, "write it with %s=1", updateFixturesEnv)
			assert.Equal(t, string(want), sb.String(), "the component changed: write the fixture again with %s=1", updateFixturesEnv)
		})
	}
}

// The answers the fixtures' model cards carry: every one of the four badges, with the long condition a conditional card says.
var (
	yesAnswer         = commercial.FromInfo(modellicense.Info{Commercial: modellicense.Yes, LicenseName: "Apache License 2.0"})
	conditionalAnswer = commercial.FromInfo(modellicense.Info{Commercial: modellicense.Conditional, LicenseName: "LTX-2.x Community License Agreement", Condition: "年間売上が 1,000 万米ドル（子会社・関連会社を合算）未満の個人・組織に限る"})
	noAnswer          = commercial.FromInfo(modellicense.Info{Commercial: modellicense.No, LicenseName: "Qwen RESEARCH LICENSE AGREEMENT", Notice: "研究・評価などの非商用の用途にだけ使ってください。"})
	unknownAnswer     = commercial.FromInfo(modellicense.UnknownInfo(modellicense.NotChecked))
)

// fixtureCard is the card of a model as the handler makes it (handler/modelcards.FromInfo): the name, the line of the kind and the price, and the commercial-use answer.
func fixtureCard(name, meta string, answer commercial.View) modelcard.Card {
	return modelcard.Card{Name: name, Meta: meta, Icon: atoms.IconImage, Commercial: &answer}
}

func gentestCompose(media string, models []gentest.ModelChoice) gentest.Compose {
	return gentest.Compose{
		Media: media, Models: models, Filter: modelpick.Filter{ID: "gt-model-bar", Key: "gentest-image", Action: "/generation-test/models", Target: "#gt-model-results", Facets: modelpick.Facets{Adult: true, Commercial: true, Available: true}}, Prompts: []gentest.PromptText{{}}, Count: "1", Aspect: "16:9",
		Resolutions: []string{"720p", "1080p"}, Durations: []string{"5", "10"}, Resolution: "720p", Duration: "5",
		MaxPrompt: 4000, MaxCount: 20, MaxItems: 50, MaxReferences: 10, MaxCostUSD: "$5.00", Translate: true, // #913: the switch is drawn on
	}
}

func gentestVideoInputsCompose() gentest.Compose {
	c := gentestCompose("video", []gentest.ModelChoice{
		{ID: "i2v", Label: "Wan 2.2 I2V", Source: "ローカル", Price: "無料（ローカル）", Media: "video", RequiresFirstFrame: true},
		{ID: "t2v", Label: "Wan 2.2 T2V", Source: "ローカル", Price: "無料（ローカル）", Media: "video"},
	})
	c.MaxImageBytes = 20 << 20
	c.Picked = []gentest.Ref{
		{Value: "history::r1", Label: "FLUX・a red fox", Role: "reference"},
		{Value: "history::r2", Label: "FLUX・a blue fox", Role: "reference"},
	}
	return c
}

func gentestRefsCompose() gentest.Compose {
	thumb := func(color string) string {
		return "data:image/svg+xml," + url.PathEscape(`<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64"><rect width="64" height="64" fill="`+color+`"/></svg>`)
	}
	c := gentestCompose("image", []gentest.ModelChoice{
		{ID: "edit", Label: "Qwen Image Edit", Source: "ローカル", Price: "無料（ローカル）", Selected: true, Media: "image", RefMode: "edit", RefRoles: []string{"reference", "face", "style", "edit", "pose"}, CanLoRA: true},
		{ID: "i2i", Label: "SDXL", Source: "ローカル", Price: "無料（ローカル）", Media: "image", RefMode: "img2img", RefRoles: []string{"reference"}},
		{ID: "plain", Label: "FLUX.1 schnell", Source: "ローカル", Price: "無料（ローカル）", Media: "image"},
		// #1096: GPT Image 2.6 through the API key takes complexity, GIF / SVG and the markup role; its ChatGPT-subscription twin is refused them.
		{ID: "gpt", Label: "GPT Image 2.6 Flare", Source: "クラウド", Price: "単価なし（見積りの合計に入りません）", Media: "image", RefMode: "edit", RefRoles: []string{"reference", "edit", "markup"}, GPTImage: true},
		{ID: "gpt-sub", Label: "GPT Image 2.6 Flare（ChatGPT）", Source: "ChatGPT サブスク", Price: "単価なし（見積りの合計に入りません）", Media: "image", RefMode: "edit", RefRoles: []string{"reference", "edit"}, GPTRefusal: gptimage.SubscriptionRefusal},
	})
	c.GPT = gentestgpt.Data{
		Offered: true, Complexities: gptimage.Complexities(), Formats: []string{gptimage.FormatGIF, gptimage.FormatSVG},
		MinFrames: gptimage.MinFrameCount, MaxFrames: gptimage.MaxFrameCount, MinMS: gptimage.MinFrameDurationMS, MaxMS: gptimage.MaxFrameDurationMS,
	}
	c.MaxImageBytes, c.Poses = 20<<20, true                                                                                                                                                                                                                 // #986: the pose picker is offered
	c.LoRAField = &modelpick.FieldData{ID: "gt-lora-name", Label: "LoRA", URL: "/model-picker/lora?media=image", Inputs: []modelpick.Input{{Name: "lora", Key: "value", Value: "face-a.safetensors"}}, Current: modelcard.Card{Name: "face-a.safetensors"}} // #1011
	strength := func(v float64) *float64 { return &v }
	c.Picked = []gentest.Ref{
		{Value: "history::r1", Label: "FLUX・a red fox", ThumbURL: thumb("#c0392b"), Role: "reference", Strength: strength(0.7)},
		{Value: "history::r2", Label: "FLUX・a blue fox", ThumbURL: thumb("#2980b9"), Role: "face", Strength: strength(0.5)},
		{Value: "history::r3", Label: "FLUX・a green fox", ThumbURL: thumb("#27ae60"), Role: "style", Strength: strength(0.9)},
	}
	return c
}
