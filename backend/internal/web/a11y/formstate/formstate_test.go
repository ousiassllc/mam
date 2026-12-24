// Package formstate checks the form states and panels of the guide's §4 "UI 部品（基本）" that Issues #1258 and #1264-#1268 brought in line: the disabled look of a
// field (.5; a button is .4), the rule under the head row of a table, the --bone of a panel inside a card, the checkbox and the switch. It is a package of its own because
// the directory of the a11y checks is full (linterly).
package formstate_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/testenv"
	"github.com/ousiassllc/mam/backend/internal/web/a11y/uisrc"
	"github.com/ousiassllc/mam/backend/internal/web/atoms"
	"github.com/ousiassllc/mam/backend/internal/web/molecules/settingsui"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/modelmgr"
	"github.com/ousiassllc/mam/backend/internal/web/organisms/modelmgr/runtimecard"
)

func read(t *testing.T, elem ...string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(append([]string{testenv.ModuleRoot(t)}, elem...)...))
	require.NoError(t, err)
	return string(raw)
}

func classOf(t *testing.T, html string) string {
	t.Helper()
	m := regexp.MustCompile(`class="([^"]*)"`).FindStringSubmatch(html)
	require.NotNil(t, m, html)
	return m[1]
}

// A disabled field is opacity .5 with the not-allowed cursor (guide §4 "フォーム"): the class that Input, Select and Textarea share says it once, so every field of the app
// does, and a screen does not add a value of its own (a .6 or a .4, which is the button's).
func TestFields_DisabledIsHalfOpacityAndNotAllowed(t *testing.T) {
	for name, c := range map[string]templ.Component{
		"Input":    atoms.Input(atoms.FieldMd, "", templ.Attributes{"disabled": true}),
		"Select":   atoms.Select(atoms.FieldSm, "w-full", templ.Attributes{"disabled": true}),
		"Textarea": atoms.Textarea(atoms.FieldLg, "", templ.Attributes{"disabled": true}, ""),
	} {
		class := classOf(t, uisrc.Render(t, c))
		assert.Contains(t, strings.Fields(class), "disabled:opacity-50", name)
		assert.Contains(t, strings.Fields(class), "disabled:cursor-not-allowed", name)
	}
}

var fieldTag = regexp.MustCompile(`<(?:input|select|textarea)\b|atoms\.(?:Input|Select|Textarea)\(`)

// No source gives a field its own disabled opacity: the ones of the screens (world_state_field's .6, the timeline clip's .4) are the shared .5.
func TestSources_NoFieldHasADisabledOpacityOtherThanHalf(t *testing.T) {
	checked := 0
	for _, path := range uisrc.ColorSources(t) {
		src, err := os.ReadFile(path)
		require.NoError(t, err)
		lines := strings.Split(string(src), "\n")
		for n, line := range lines {
			if !fieldTag.MatchString(line) {
				continue
			}
			// A tag whose attributes run over several lines (the textarea of the timeline clip) is read to the line that closes it.
			for m := n; !strings.Contains(lines[m], ">") && m+1 < len(lines); m++ {
				line += "\n" + lines[m+1]
			}
			for _, token := range uisrc.Tokens(line) {
				if strings.HasPrefix(token, "disabled:opacity-") {
					checked++
					assert.Equal(t, "disabled:opacity-50", token, "%s:%d: a field is disabled at .5 (a button is .4)", path, n+1)
				}
			}
		}
	}
	assert.GreaterOrEqual(t, checked, 5, "the walk found the fields of the timeline clip")
}

// The head row of a settings table has the rule under it (guide §4 "テーブル": 見出し行 ＋下線 1px).
func TestSettingsTable_HeadRowHasARuleUnderIt(t *testing.T) {
	html := uisrc.Render(t, settingsui.SettingsTable("rows", "caption", []settingsui.Column{{Header: "Name"}}))
	m := regexp.MustCompile(`<thead class="([^"]*)"`).FindStringSubmatch(html)
	require.NotNil(t, m, html)
	assert.Contains(t, strings.Fields(m[1]), "border-b")
	assert.Contains(t, strings.Fields(m[1]), "border-border")
}

// A panel inside a card (the failure text of an engine or a runtime, a command to copy) is --bone, not the --surface of the card it lies on (guide §4 "カード").
func TestNestedPanels_AreBoneNotTheCardSurface(t *testing.T) {
	var sb strings.Builder
	failed := modelmgr.Engine{Supported: true, Writable: true, Installed: true, State: "failed", ProcessError: "exit 1"}
	rt := runtimecard.Runtime{ID: "r1", Name: "Voice", Supported: true, Writable: true, Installed: true, State: "failed", ProcessError: "exit 1"}
	for _, c := range []templ.Component{modelmgr.EngineCard(failed), runtimecard.RuntimeCard(rt)} {
		require.NoError(t, c.Render(context.Background(), &sb))
	}
	pre := regexp.MustCompile(`<pre class="([^"]*)"[^>]*data-testid="mm-(?:engine|runtime)-failure"`).FindAllStringSubmatch(sb.String(), -1)
	require.Len(t, pre, 2)
	for _, m := range pre {
		assert.Contains(t, strings.Fields(m[1]), "bg-bone")
		assert.NotContains(t, strings.Fields(m[1]), "bg-surface")
	}
	assert.Regexp(t, `<pre class="[^"]*\bbg-bone\b[^"]*"[^>]*data-testid="mm-facefusion-cmd"`, read(t, "backend", "internal", "web", "organisms", "modelmgr", "companion", "facefusion", "section.templ"), "the command block of the FaceFusion steps")
}

// A button-like choice (a chat option, a chip) is dimmed to .6 when it is disabled: at .4 its title is 2.8:1 in Light and its supporting text 1.8:1 (a button's .4 holds only a bold label), at .6 they are 5.3:1 and 2.6:1.
func TestDisabledChoices_AreDimmedToKeepTheirText(t *testing.T) {
	for _, file := range []string{
		"organisms/gentest/chat/thread.templ",
		"organisms/settings/credentials/provider.templ",
		"organisms/settings/audio/card.templ",
	} {
		src := read(t, "backend", "internal", "web", filepath.FromSlash(file))
		assert.Regexp(t, `disabled:opacity-60`, src, file)
		assert.NotRegexp(t, `disabled:opacity-40`, src, file)
	}
}

// The supporting text of a chat option is --ink when the option is off (a disabled card, or a group that was answered): the --mute-on-soft of a live card thinned to .6 was measured at 2.07:1 in Light and 2.34:1 in Dark (small thin glyphs), under the 2.5:1 that any card's supporting text keeps.
func TestDisabledChatOption_SupportingTextTakesTheInk(t *testing.T) {
	src := read(t, "backend", "internal", "web", "organisms", "gentest", "chat", "thread.templ")
	assert.Regexp(t, `text-mute-on-soft group-disabled:text-ink in-data-answered:text-ink">\{ o\.Detail \}`, src)
	assert.Regexp(t, `class="group flex [^"]*disabled:opacity-60`, src)
}

// In forced colours the switch names the system's: its focus ring is Highlight, and a disabled one that is on (GrayText track, Canvas thumb) is not the enabled one.
func TestSwitch_ForcedColoursShowFocusAndDisabledOn(t *testing.T) {
	_, forced, found := strings.Cut(read(t, "static", "src", "css", "switch.css"), "@media (forced-colors: active)")
	require.True(t, found)
	const sw = `input\[type="checkbox"\]\[role="switch"\]`
	assert.Regexp(t, sw+`:focus-visible \{\s*outline-color: Highlight;`, forced)
	assert.Regexp(t, sw+`:checked:disabled \{\s*background-color: GrayText;`, forced)
	assert.Regexp(t, sw+`:checked:disabled::before \{\s*background-color: Canvas;`, forced)
}

// The checkbox is the guide's (§4 "フォーム": 18px, --r-sm, an outer edge of --mute) from one stylesheet that the page loads, and a high-contrast mode keeps the system's.
func TestCheckbox_IsTheGuidesBox(t *testing.T) {
	css := read(t, "static", "src", "css", "checkbox.css")
	for _, want := range []string{
		"appearance: none;",
		"width: 1.125rem;",
		"height: 1.125rem;",
		"border: 1px solid var(--mute);",
		"border-radius: var(--radius-sm);",
		"background-color: var(--accent);",
		"opacity: 0.5;",
		"@media (forced-colors: active)",
		"display: none;",
	} {
		assert.Contains(t, css, want)
	}
	assert.Contains(t, read(t, "static", "src", "css", "app.css"), `@import "./checkbox.css" layer(components);`, "in the components layer, so that sr-only and size utilities win")
}
