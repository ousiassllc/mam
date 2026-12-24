package sidenav_test

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/web/navstate"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/modelmgr/mmcat"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/sidenav"
	"github.com/ousiassllc/mam/backend/internal/web/themestate"
)

func render(ctx context.Context, t *testing.T, s sidenav.State) string {
	t.Helper()
	var sb strings.Builder
	require.NoError(t, sidenav.Nav(s).Render(ctx, &sb))
	return sb.String()
}

func TestNav_IsOneLandmarkWithALinkPerScreenAndTheCurrentOneMarked(t *testing.T) {
	html := render(t.Context(), t, sidenav.At(sidenav.GenerationTest))

	assert.Equal(t, 1, strings.Count(html, `<nav id="sidenav" aria-label="メニュー"`))
	assert.Equal(t, len(sidenav.Screens()), strings.Count(html, `data-testid="sidenav-item"`))
	assert.Equal(t, 1, strings.Count(html, `aria-current="page"`))
	assert.Contains(t, html, `data-key="generation-test" aria-current="page"`)
	assert.NotContains(t, html, `id="sidenav-views"`, "no Project: no views")
}

// A folded menu hides the label of an entry from the eye only: the link keeps its text for a screen reader, and carries the
// label as a tooltip.
func TestNav_LabelsStayInTheTextOfTheLinksWhenFolded(t *testing.T) {
	for _, folded := range []bool{false, true} {
		html := render(navstate.With(t.Context(), folded), t, sidenav.At(sidenav.Projects))
		for _, it := range sidenav.Screens() {
			assert.Contains(t, html, `data-tooltip="`+it.Label+`" data-tooltip-clip`)
			assert.Contains(t, html, `truncate max-md:sr-only group-data-[folded=true]:sr-only" data-tooltip-clipped>`+it.Label+`</span>`, "the text is there, visually hidden by the CSS")
		}
		assert.Regexp(t, `<svg[^>]*aria-hidden="true"`, html, "the icons are decoration")
	}
}

// The top of the menu is the logo of Nefos Video: the mark with the name as text while the menu is open and the mark when it is folded, each in a Light and a Dark
// file (brand.css shows the one of the theme), and the name as text for a screen reader.
func TestNav_ShowsTheLogoInBothThemesAndNamesTheProduct(t *testing.T) {
	html := render(t.Context(), t, sidenav.At(sidenav.Projects))

	for _, file := range []string{"mark-light.svg", "mark-dark.svg", "icon-32-light.png", "icon-32-dark.png"} {
		assert.Contains(t, html, `src="/static/brand/`+file+`"`)
		assert.FileExists(t, filepath.Join("..", "..", "..", "..", "..", "static", "brand", file))
	}
	assert.Equal(t, 2, strings.Count(html, `class="brand-light `))
	assert.Equal(t, 2, strings.Count(html, `class="brand-dark `))
	assert.Contains(t, html, `<span class="sr-only">Nefos Video</span>`)
}

func TestNav_FoldStateIsDrawnFromTheRequestAndNamesTheButtonForIt(t *testing.T) {
	open := render(navstate.With(t.Context(), false), t, sidenav.At(sidenav.Projects))
	assert.Contains(t, open, `data-folded="false"`)
	assert.Contains(t, open, `aria-expanded="true" aria-label="`+sidenav.LabelFold+`"`)

	folded := render(navstate.With(t.Context(), true), t, sidenav.At(sidenav.Projects))
	assert.Contains(t, folded, `data-folded="true"`)
	assert.Contains(t, folded, `aria-expanded="false" aria-label="`+sidenav.LabelOpen+`"`)

	for _, html := range []string{open, folded} {
		assert.Contains(t, html, `data-cookie="`+navstate.CookieName+`"`, "the script writes the cookie the server reads")
		assert.Contains(t, html, `data-cookie-folded="`+navstate.Folded+`"`)
		assert.Contains(t, html, `aria-controls="sidenav"`)
	}
}

// The menu has the button that switches between the Light and the Dark theme; the script writes the cookie the server reads.
func TestNav_HasTheThemeButtonNamedForWhatItDoes(t *testing.T) {
	html := render(t.Context(), t, sidenav.At(sidenav.Projects))

	assert.Contains(t, html, `data-theme-toggle`)
	assert.Contains(t, html, `data-theme-cookie="`+themestate.CookieName+`"`)
	assert.Contains(t, html, `aria-label="`+sidenav.LabelTheme+`"`)
}

// The text of the theme button is a part of its name (WCAG 2.5.3) and stays on one line in the open menu (224px), where the whole name broke into two (#1160).
func TestNav_ThemeButtonTextIsPartOfItsNameAndDoesNotWrap(t *testing.T) {
	html := render(t.Context(), t, sidenav.At(sidenav.Projects))

	assert.Contains(t, sidenav.LabelTheme, sidenav.TextTheme)
	assert.Contains(t, html, `whitespace-nowrap`)
	assert.Contains(t, html, `>`+sidenav.TextTheme+`</span>`)
	assert.NotContains(t, html, `>`+sidenav.LabelTheme+`</span>`)
}

func TestNav_ProjectViewsFollowTheScreensAndSeriesOnlyForAnEpisode(t *testing.T) {
	p := domain.Project{ID: "p1", Name: "コーヒー店"}
	html := render(t.Context(), t, sidenav.InProject(sidenav.Brief, p))

	assert.Contains(t, html, `id="sidenav-views"`)
	assert.Contains(t, html, `aria-labelledby="sidenav-project"`, "the list of views is named by the Project")
	assert.Contains(t, html, `id="sidenav-project"`)
	assert.Contains(t, html, "コーヒー店")
	assert.Regexp(t, regexp.MustCompile(`data-key="brief" aria-current="page"`), html)
	assert.Equal(t, 1, strings.Count(html, `aria-current="page"`))
	assert.Less(t, strings.Index(html, `id="sidenav-screens"`), strings.Index(html, `id="sidenav-views"`))
	assert.Equal(t, len(sidenav.Screens())+len(sidenav.Views(p)), strings.Count(html, `data-testid="sidenav-item"`))
	assert.NotContains(t, html, `data-key="series"`)
}

func TestViews_SeriesIsOneMoreViewOfAnEpisode(t *testing.T) {
	p := domain.Project{ID: "p1", Name: "x", SeriesID: "s1"}
	items := sidenav.Views(p)

	assert.Equal(t, sidenav.Series, items[len(items)-1].Key)
	assert.Equal(t, "/series/s1", items[len(items)-1].Href)
}

func TestNav_HiddenDrawsNothing(t *testing.T) {
	assert.Empty(t, render(t.Context(), t, sidenav.Off()))
}

func TestNav_EveryEntryHasAUniqueKeyAndHref(t *testing.T) {
	seen := map[string]bool{}
	for _, it := range append(sidenav.Screens(), sidenav.Views(domain.Project{ID: "p", SeriesID: "s"})...) {
		assert.False(t, seen[string(it.Key)], "key %s", it.Key)
		assert.False(t, seen[it.Href], "href %s", it.Href)
		seen[string(it.Key)], seen[it.Href] = true, true
		assert.NotEmpty(t, it.Label)
		assert.NotEmpty(t, it.Icon)
	}
}

// The model manager's pages carry the second level under the screens: the heading names the list, the overview and the categories are entries, and an entry of the
// page that is shown is "page" (the screen's own entry says "true" on a category).
func TestNav_TheModelManagerHasASecondLevel(t *testing.T) {
	cats := mmcat.All()
	overview := render(t.Context(), t, sidenav.InModelManager("", cats))
	assert.Contains(t, overview, `id="sidenav-mm"`)
	assert.Contains(t, overview, `aria-labelledby="sidenav-mm"`)
	assert.Equal(t, len(sidenav.Screens())+1+len(cats), strings.Count(overview, `data-testid="sidenav-item"`))
	assert.Regexp(t, `data-key="model-manager" aria-current="page"`, overview)
	assert.Regexp(t, `data-key="model-manager:overview" aria-current="page"`, overview)
	assert.Equal(t, 2, strings.Count(overview, `aria-current="page"`))

	page := render(t.Context(), t, sidenav.InModelManager(mmcat.FaceCheck, cats))
	assert.Regexp(t, `data-key="model-manager" aria-current="true"`, page)
	assert.Regexp(t, `data-key="model-manager:face-check" aria-current="page"`, page)
	assert.Equal(t, 1, strings.Count(page, `aria-current="page"`))
	assert.NotContains(t, render(t.Context(), t, sidenav.At(sidenav.Projects)), `id="sidenav-mm"`)
}

// A second level that does not fit scrolls inside its own box, under the heading and above the theme button: the list (every entry of it) is in the scroller, not
// beside it, so the last entries never lie under the button that closes the menu (#1269: the third entry showed 4px over it in Dark). The scroller thins out at its bottom edge
// while there is more below (data-scroll-fade, scroll-fade.ts), in Light and in Dark alike, so that a cut entry reads as "the list goes on". Its frame (the flex item that has the
// height) is the parent of the scroller: scroll-fade.ts (data-scroll-peek) sizes the scroller inside it to whole entries and a peek of the next one.
func TestNav_TheSecondLevelScrollsInsideItsOwnBox(t *testing.T) {
	out := render(t.Context(), t, sidenav.InModelManager("", mmcat.All()))
	scroller := regexp.MustCompile(`(?s)<div class="[^"]*overflow-y-auto[^"]*" data-testid="sidenav-mm-scroll" data-scroll-fade data-scroll-peek>(.*?)</ul>`).FindStringSubmatch(out)
	if assert.Len(t, scroller, 2, "no scroller around the second level") {
		assert.Contains(t, scroller[1], `id="sidenav-mm-views"`)
		assert.Equal(t, 1+len(mmcat.All()), strings.Count(scroller[1], `data-testid="sidenav-item"`))
	}
	assert.Less(t, strings.Index(out, `id="sidenav-mm"`), strings.Index(out, `data-testid="sidenav-mm-scroll"`))
}
