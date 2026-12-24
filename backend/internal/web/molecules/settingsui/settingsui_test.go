package settingsui_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/molecules/help"
	"github.com/ousiassllc/mam/backend/internal/web/molecules/settingsui"
)

func render(t *testing.T, c templ.Component) string {
	t.Helper()
	var sb strings.Builder
	require.NoError(t, c.Render(context.Background(), &sb))
	return sb.String()
}

// The current category is told by aria-current and, not by colour alone, by a heavier weight and a border; the others are
// plain links (no hx-boost: a move is a page load).
func TestNav_MarksOnlyTheCurrentCategoryAndLinksAreNotBoosted(t *testing.T) {
	html := render(t, settingsui.Nav([]settingsui.NavItem{
		{Href: "/settings", Label: "概要"},
		{Href: "/settings/api-keys", Label: "API キーとログイン", Current: true},
		{Href: "/settings/update", Label: "バージョンとアップデート"},
	}))

	assert.Contains(t, html, `<nav aria-label="設定"`)
	assert.Equal(t, 1, strings.Count(html, `aria-current="page"`))
	assert.Equal(t, 3, strings.Count(html, "<a href="))
	assert.NotContains(t, html, "hx-")
	current := html[strings.Index(html, `href="/settings/api-keys"`):]
	current = current[:strings.Index(current, "</a>")]
	assert.Contains(t, current, `aria-current="page"`)
	assert.Contains(t, current, "bg-accent-soft", "the current one is told by its background and colour, not by a heavier weight")
	assert.NotContains(t, current, "font-medium")
	assert.Contains(t, current, "border-accent")
	assert.NotContains(t, html, "text-neutral-500")
}

func TestCategory_IsTheH2OfItsContentAndNamedByIt(t *testing.T) {
	ctx := templ.WithChildren(context.Background(), templ.Raw("<p>CONTENT</p>"))
	var sb strings.Builder
	require.NoError(t, settingsui.Category("概要", help.Text("EXPLANATION")).Render(ctx, &sb))
	html := sb.String()

	assert.Contains(t, html, `<section id="settings-category" aria-labelledby="settings-category-title"`)
	assert.Contains(t, html, `<h2 id="settings-category-title"`)
	assert.Less(t, strings.Index(html, "概要"), strings.Index(html, "CONTENT"))
	assert.Less(t, strings.Index(html, "data-help-panel"), strings.Index(html, "EXPLANATION"), "the explanation is in the popover")
	assert.Less(t, strings.Index(html, "<h2"), strings.Index(html, "data-help-toggle"), "the button is beside the h2")

	var bare strings.Builder
	require.NoError(t, settingsui.Category("概要", nil).Render(ctx, &bare))
	assert.NotContains(t, bare.String(), "data-help", "no explanation, no button")
}

// A card with a help has the "?" beside its title and the panel under it, named after the card; one without has none.
func TestCardItem_HasItsHelpBesideTheTitleOnlyWhenGiven(t *testing.T) {
	card := settingsui.Card{ID: "chatgpt-card-codex", Title: "Codex", Help: help.Text("長い説明"), State: "ログイン済み"}
	html := render(t, settingsui.CardItem(card))

	assert.Contains(t, html, `aria-label="Codexの説明"`)
	assert.Less(t, strings.Index(html, "<h3"), strings.Index(html, "data-help-toggle"))
	assert.Less(t, strings.Index(html, "data-help-panel"), strings.Index(html, "長い説明"))
	assert.Contains(t, html, "ログイン済み", "the state is on the card, not in the help")

	card.Help = nil
	assert.NotContains(t, render(t, settingsui.CardItem(card)), "data-help")
}

// A card is one list item with the id that a save replaces; the title is a heading of the level given, the state is a
// badge with words, and out of band replacement is asked for only on request.
func TestCardItem_IsAListItemWithItsIDStateAndButtonsAndReplacesItselfOnlyWhenAsked(t *testing.T) {
	card := settingsui.Card{
		ID: "credential-row-kling", TestID: "credential-row", Attrs: templ.Attributes{"data-provider": "kling"},
		Title: "Kling", Tone: atoms.BadgeOK, State: "設定済み", Description: "動画生成", Summary: "要約", Notice: "保存しました",
	}
	ctx := templ.WithChildren(context.Background(), templ.Raw("<button>操作</button>"))
	renderCard := func(c settingsui.Card) string {
		var sb strings.Builder
		require.NoError(t, settingsui.CardItem(c).Render(ctx, &sb))
		return sb.String()
	}

	html := renderCard(card)
	assert.Contains(t, html, `<li id="credential-row-kling" data-testid="credential-row"`)
	assert.Contains(t, html, `data-provider="kling"`)
	assert.Contains(t, html, `<h3 class="min-w-0 break-words text-sm font-semibold text-ink">Kling</h3>`)
	assert.Contains(t, html, "設定済み")
	assert.Contains(t, html, `role="status">保存しました`)
	assert.Contains(t, html, "<button>操作</button>")
	assert.NotContains(t, html, "hx-swap-oob")
	assert.NotContains(t, html, "text-neutral-500")

	card.OOB, card.TitleLevel = true, 4
	html = renderCard(card)
	assert.Contains(t, html, `hx-swap-oob="true"`)
	assert.Contains(t, html, "<h4 ")
	assert.NotContains(t, html, "<h3 ")
}

func TestCardItem_DefaultTestIDAndNoEmptyParts(t *testing.T) {
	var sb strings.Builder
	require.NoError(t, settingsui.CardItem(settingsui.Card{ID: "x-1", Title: "X"}).Render(context.Background(), &sb))

	assert.Contains(t, sb.String(), `data-testid="settings-card"`)
	assert.NotContains(t, sb.String(), "<p ", "no description, summary or notice: no empty paragraph")
}

// A table is named by its caption, its columns are headers with a scope, the first cell of a row is the header of the
// row, and a row replaces itself out of band only when asked.
func TestSettingsTable_HasACaptionColumnHeadersRowHeadsAndRowsThatReplaceThemselvesOnRequest(t *testing.T) {
	row := func(r settingsui.TableRow) string {
		ctx := templ.WithChildren(context.Background(), templ.Raw(`<td>X</td>`))
		var sb strings.Builder
		require.NoError(t, settingsui.TableRowItem(r).Render(ctx, &sb))
		return sb.String()
	}
	ctx := templ.WithChildren(context.Background(), templ.Raw("<tr><td>ROW</td></tr>"))
	var sb strings.Builder
	require.NoError(t, settingsui.SettingsTable("llm-table", "Agent ごとの割り当て", []settingsui.Column{
		{Header: "Agent"}, {Header: "用途", Class: "hidden lg:table-cell"}, {Header: "操作", SROnly: true},
	}).Render(ctx, &sb))
	html := sb.String()

	assert.Contains(t, html, `<caption class="sr-only">Agent ごとの割り当て</caption>`)
	assert.Regexp(t, `<div class="relative overflow-x-auto[^"]*" tabindex="0" role="region" aria-label="Agent ごとの割り当て">`, html, "the box that scrolls sideways is a region of its name, reached by the keyboard (B6)")
	assert.Equal(t, 3, strings.Count(html, `<th scope="col"`))
	assert.Contains(t, html, `<tbody id="llm-table"`)
	assert.Contains(t, html, `hidden lg:table-cell`)
	assert.Contains(t, html, `<span class="sr-only">操作</span>`)
	assert.Less(t, strings.Index(html, "</thead>"), strings.Index(html, "ROW"))

	plain := row(settingsui.TableRow{ID: "llm-row-writer", TestID: "llm-row", Attrs: templ.Attributes{"data-agent": "writer"}})
	assert.Contains(t, plain, `<tr id="llm-row-writer" data-testid="llm-row"`)
	assert.Contains(t, plain, `data-agent="writer"`)
	assert.NotContains(t, plain, "hx-swap-oob")
	assert.Contains(t, row(settingsui.TableRow{ID: "llm-row-writer", OOB: true}), `hx-swap-oob="true"`)

	ctx = templ.WithChildren(context.Background(), templ.Raw("Writer"))
	sb.Reset()
	require.NoError(t, settingsui.RowHead("").Render(ctx, &sb))
	assert.Contains(t, sb.String(), `<th scope="row"`)
	assert.NotContains(t, html+sb.String(), "text-neutral-500")
}

// A card can carry marks (the risk of a route: "非公式", "商用注意") before its state: they are badges with words, in the
// order given, and a card without them has the state alone.
func TestCardItem_MarksComeBeforeTheStateAndAreBadgesWithWords(t *testing.T) {
	card := settingsui.Card{
		ID: "chatgpt-card-image", Title: "画像生成", State: "オフ", Tone: atoms.BadgeNeutral,
		Marks: []settingsui.Mark{{Tone: atoms.BadgeWarn, Text: "非公式"}, {Tone: atoms.BadgeWarn, Text: "商用注意"}}, Class: "chosen",
	}
	html := render(t, settingsui.CardItem(card))

	assert.Contains(t, html, `class="flex min-w-0 flex-col gap-2 rounded-lg border border-border bg-card p-4 chosen"`)
	assert.Less(t, strings.Index(html, "非公式"), strings.Index(html, "商用注意"))
	assert.Less(t, strings.Index(html, "商用注意"), strings.Index(html, "オフ"))

	card.Marks, card.State = nil, ""
	assert.NotContains(t, render(t, settingsui.CardItem(card)), "inline-block rounded-full", "no badge when there is nothing to say")
}

func renderWith(t *testing.T, c templ.Component, children string) string {
	t.Helper()
	body := templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := io.WriteString(w, children)
		return err
	})
	var sb strings.Builder
	require.NoError(t, c.Render(templ.WithChildren(context.Background(), body), &sb))
	return sb.String()
}

// A Banner is the box of one cause: the title, the lines and the one button, in the ink of the page with an icon, no line at the left and no colour of a state.
func TestBanner_HoldsTheTitleAndItsChildrenWithoutAStateColour(t *testing.T) {
	html := renderWith(t, settingsui.Banner(atoms.IconKey, "alert", "x-banner", "足りません"), `<ul><li>一行</li></ul><a href="/settings/api-keys">API キーを設定</a>`)

	assert.Contains(t, html, `role="alert"`)
	assert.Contains(t, html, `data-testid="x-banner"`)
	assert.Contains(t, html, `flex gap-3 rounded-lg border border-border bg-surface p-3 text-sm`)
	assert.NotContains(t, html, `border-l`, "the line at the left is for a quote and the current place only (#1220)")
	assert.Contains(t, html, `>足りません</p>`)
	assert.Contains(t, html, `<li>一行</li>`)
	assert.Contains(t, html, `API キーを設定</a>`)
	for _, colour := range []string{"warning", "danger", "success", "info"} {
		assert.NotContains(t, html, colour)
	}
}

// A Note is one quiet sentence with an icon, in the ink of the page.
func TestNote_IsTheSentenceInTheInkOfThePage(t *testing.T) {
	html := renderWith(t, settingsui.Note(atoms.IconInfo, "status", "x-note"), "固定されています")

	assert.Contains(t, html, `role="status"`)
	assert.Contains(t, html, `data-testid="x-note"`)
	assert.Contains(t, html, `text-ink`)
	assert.Contains(t, html, `固定されています`)
	assert.NotContains(t, html, "warning")
}
