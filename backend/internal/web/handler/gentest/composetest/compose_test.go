package composetest_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/service/gentest/gentesttest"
	"github.com/ousiassllc/mam/backend/internal/web/paths"
)

func TestPageListsEveryModelAndSaysWhyOneCannotBeChosen(t *testing.T) {
	s := newScreen(t, gentesttest.WithoutBackend(domain.ModelNanoBananaLite))
	body := s.page(paths.GenerationTest() + "?tier=detail&mf=1&available_only=0") // "選べるものだけ" off: the model that cannot be called is listed with why
	assert.Contains(t, body, `data-testid="gt-form"`)
	assert.Contains(t, body, `value="flux-2"`)
	assert.Contains(t, body, `value="nano-banana"`)
	assert.Contains(t, body, "$0.0300 / 枚", "the unit price is shown")
	disabled := regexp.MustCompile(`(?s)data-model="nano-banana-lite".*?data-testid="model-reason"[^>]*><span class="break-words">([^<]+)<`).FindStringSubmatch(body)
	require.Len(t, disabled, 2, "an unavailable model is listed, with its reason")
	assert.Contains(t, disabled[1], "API キー")
	assert.Contains(t, body, `name="prompt"`)
	assert.Contains(t, body, `name="negative"`)
	assert.NotContains(t, body, `name="resolution"`, "an image has no resolution")
}

// #906: the models are cards to tap (a checkbox that is hidden but still the control), and what each model takes and why
// one cannot be chosen are in the "?" help, not on every card.
func TestModelCardsAreSelectableAndTheirNotesAreInTheHelp(t *testing.T) {
	s := newScreen(t, gentesttest.WithoutBackend(domain.ModelNanoBananaLite))
	body := s.page(paths.GenerationTest() + "?model=nano-banana&mf=1&available_only=0")

	card := func(id string) string {
		m := regexp.MustCompile(`(?s)<li [^>]*data-model="` + id + `"[^>]*>.*?</li>`).FindString(body)
		require.NotEmpty(t, m, id)
		return m
	}
	on, off, disabled := card("nano-banana"), card("flux-2"), card("nano-banana-lite")
	for _, c := range []string{on, off, disabled} {
		assert.Contains(t, c, `type="checkbox" name="model"`, "one control per card: it is what the form posts and what a screen reader reads")
		assert.Contains(t, c, `class="peer sr-only"`, "the control is hidden; the card is its label")
		assert.Contains(t, c, "peer-checked:border-accent", "the selection shows on the card")
		assert.Contains(t, c, "", "the keyboard focus shows on the card")
		assert.NotContains(t, c, "シード", "the notes of a model are not on its card")
		assert.NotContains(t, c, "ネガティブ")
		assert.NotContains(t, c, "参照画像")
		assert.NotContains(t, c, "text-warning", "no yellow line per card")
	}
	assert.Regexp(t, `name="model" value="nano-banana" checked`, on, "a model in the link is selected")
	assert.NotContains(t, off, `" checked`, "a model that is not selected is not checked")
	assert.Contains(t, disabled, ` disabled`)
	assert.Contains(t, disabled, `aria-describedby="gt-model-nano-banana-lite-reason"`, "a screen reader hears why")

	models := regexp.MustCompile(`(?s)<fieldset[^>]*data-testid="gt-models".*?</fieldset>`).FindString(body)
	panel := regexp.MustCompile(`(?s)data-testid="gt-models-help">.*?</ul>`).FindString(models)
	require.NotEmpty(t, panel)
	assert.Contains(t, panel, "シード非対応", "what each model takes is in the help")
	assert.Contains(t, panel, "API キーが登録されていません", "so is why one cannot be chosen")
	liteHelp := regexp.MustCompile(`(?s)<li class="break-words"><span class="text-ink">nano-banana-lite</span>.*?</li>`).FindString(panel)
	require.NotEmpty(t, liteHelp)
	assert.Contains(t, liteHelp, "ネガティブ", "a model that cannot be chosen keeps what it takes in the help (#1061)")
	assert.Contains(t, liteHelp, `data-testid="gt-models-help-reason"`, "and its reason is a line of its own")
	assert.Contains(t, liteHelp, "API キーが登録されていません")

	// #1061: the chosen card keeps its accent frame under the pointer (the hover border is only for a card that is not chosen), and the dimmed card keeps its badge readable.
	assert.Contains(t, on, "peer-not-checked:hover:border-mute")
	assert.NotContains(t, on, " hover:border-mute", "a plain hover:border-mute is drawn after peer-checked:border-accent and greys the chosen frame")
	assert.Contains(t, disabled, `data-testid="model-badge-unavailable"`)
	assert.NotContains(t, disabled, "peer-disabled:opacity-60", "the whole card is not dimmed: the badge at 60 % is too faint")
	assert.Contains(t, disabled, `class="flex items-start gap-3 opacity-60" data-mp-summary`, "the picture and the words are dimmed")
	assert.NotRegexp(t, `class="[^"]*opacity-60[^"]*"[^>]*data-testid="model-badge-unavailable"`, disabled)
	start := s.page(paths.GenerationTest() + "?tier=detail")
	assert.Contains(t, start, "1 件は今は選べません", "the list starts at the models that can be chosen, and one calm line says how many cannot be")
	assert.NotContains(t, start, `data-model="nano-banana-lite"`)
	assert.NotContains(t, strings.ReplaceAll(models, panel, ""), "text-warning")
}

func TestLongLabelsAreShortAndTheirExplanationsAreInTheHelp(t *testing.T) {
	s := newScreen(t)
	for _, media := range []string{"image", "video"} {
		body := s.get(paths.GenerationTestPart("form") + "?tier=detail&media=" + media).Body.String()
		for _, long := range []string{
			"複数選べます", "そのままモデルに送ります", "最大 10 枚", "実行はまだしません。1 回に", "モデルが作れる長さに丸めます", "書き足します）",
		} {
			visible := regexp.MustCompile(`(?s)<div id="help-[0-9a-f]+" popover.*?</div>`).ReplaceAllString(body, "")
			visible = regexp.MustCompile(`(?s) data-tooltip="[^"]*"`).ReplaceAllString(visible, "") // a tooltip is not text on the page
			assert.NotContains(t, visible, long, "%s: an explanation is not on the page", media)
		}
		for _, help := range []string{"複数選べます", "そのままモデルに送ります", "最大 10 枚", "1 回に 50 件まで", "Avoid:"} {
			assert.Contains(t, body, help, "%s: it is in a help panel", media)
		}
	}
}

func TestProjectListLinksToTheScreen(t *testing.T) {
	s := newScreen(t)
	req := httptest.NewRequest(http.MethodGet, paths.Home(), nil)
	assert.Contains(t, s.send(req).Body.String(), `href="`+paths.GenerationTest()+`"`)
}

func TestSwitchingToVideoShowsItsParametersAndTheFrameInputs(t *testing.T) {
	s := newScreen(t)
	rec := s.get(paths.GenerationTestPart("form") + "?media=video&prompt=keep+me&negative=")
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()
	assert.Contains(t, body, `name="resolution"`)
	assert.Contains(t, body, `name="duration_seconds"`)
	assert.Contains(t, body, `name="upload_first"`, "the first frame")
	assert.Contains(t, body, `name="upload_last"`, "the last frame")
	assert.Contains(t, body, "keep me", "what was typed stays")
	assert.Contains(t, body, `value="runway-gen-4.5"`)
	assert.NotContains(t, body, `value="flux-2"`, "an image model is not offered for a video")

	assert.Contains(t, body, "モデルが作れる長さに丸めます", "the length's rounding is in the help")
	assert.Contains(t, s.page(paths.GenerationTest()+"?model=runway-gen-4.5"), `name="upload_first"`, "a video model in the link opens the video form")
}

func TestPromptRowAndThePromptHistoryFillTheForm(t *testing.T) {
	s := newScreen(t)
	body := s.get(paths.GenerationTestPart("prompt-row")).Body.String()
	assert.Contains(t, body, `name="prompt"`)
	assert.Contains(t, body, `name="negative"`)

	s.run(batchForm("flux-2"))
	prompts, err := s.rig.Svc.Prompts(t.Context())
	require.NoError(t, err)
	require.Len(t, prompts, 2)
	var red string
	for _, p := range prompts {
		if p.Prompt == "a red fox" {
			red = p.ID
		}
	}
	filled := s.get(paths.GenerationTestPart("prompt-row") + "?from=" + red).Body.String()
	assert.Contains(t, filled, "a red fox")
	assert.Contains(t, filled, "blurry")
	assert.Contains(t, s.page(paths.GenerationTest()+"?tier=detail&prompt="+red), "a red fox", "the history's link fills the first prompt")
	assert.Contains(t, s.page(paths.GenerationTest()+"?tier=detail"), `data-testid="gt-recent"`, "recent prompts are offered")
}

func TestPickerOffersProjectImagesAndTheHistory(t *testing.T) {
	s := newScreen(t)
	empty := s.get(paths.GenerationTestPart("picker") + "?source=history").Body.String()
	assert.Contains(t, empty, `data-testid="gt-picker-empty"`)

	id := s.run(batchForm("flux-2"))
	hist := s.get(paths.GenerationTestPart("picker") + "?source=history").Body.String()
	assert.Equal(t, 4, strings.Count(hist, `data-testid="gt-pick"`))
	assert.Contains(t, hist, `/generation-test/ref-row?ref=history::`)

	project := s.rig.NewProject()
	require.NoError(t, s.rig.SeedAsset(t.Context(), project, "asset1", "item1", "x.png"))
	proj := s.get(paths.GenerationTestPart("picker") + "?project=" + project).Body.String()
	assert.Contains(t, proj, `ref-row?ref=reference_item:`+project+`:item1`)
	assert.Equal(t, http.StatusNotFound, s.get(paths.GenerationTestPart("picker")+"?project=nope").Code)

	row := s.get(paths.GenerationTestPart("ref-row") + "?media=video&ref=history::" + s.results(id)[0].ID)
	require.Equal(t, http.StatusOK, row.Code)
	assert.Contains(t, row.Body.String(), `name="role_history::`, "a video input has a role")
	assert.Contains(t, row.Body.String(), "最初のフレーム")
	assert.Equal(t, http.StatusNotFound, s.get(paths.GenerationTestPart("ref-row")+"?ref=history::nope").Code)
	assert.Equal(t, http.StatusNotFound, s.get(paths.GenerationTestPart("ref-row")+"?ref=garbage").Code)
}
