package a11y_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The Dark theme of the guide (brand-guide §1, "ダーク背景" and "ガラス"; Issue #1253 / #1254): the page is a flat #0e0e0e (--bone), the faces (card, panel, side
// navigation, list, table) the opaque #1c1c1a (--surface), the hovered row #262624 (--row-hover), the selected one #2a2a2a (--accent-soft), no #000, and
// only what floats (the modal, the popover, the toast) is glass; the modal's fill is the least see-through (Issue #1287). These tests read static/src/css/tokens.css, the one place the values are written.

// block returns the text of the block of tokens.css that opens with opener, up to its closing brace.
func block(t *testing.T, opener string) string {
	t.Helper()
	css := tokensCSS(t)
	i := strings.Index(css, opener)
	require.GreaterOrEqual(t, i, 0, "tokens.css has %q", opener)
	rest := css[i+len(opener):]
	return rest[:strings.Index(rest, "}")]
}

// declarations returns the "--name: value;" lines of a block, trimmed and sorted.
func declarations(blockText string) []string {
	var out []string
	for _, l := range strings.Split(blockText, "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "--") || strings.HasPrefix(l, "color-scheme") {
			out = append(out, l)
		}
	}
	sort.Strings(out)
	return out
}

const (
	darkMediaOpener = `:root:not([data-theme="light"]) {`
	darkAttrOpener  = `:root[data-theme="dark"] {`
)

// The two Dark blocks (the OS asks for dark and the page has no theme of its own; the page asks for dark) are one theme: they say the same, token by token.
func TestTokens_TheTwoDarkBlocksSayTheSame(t *testing.T) {
	media, attr := declarations(block(t, darkMediaOpener)), declarations(block(t, darkAttrOpener))
	require.NotEmpty(t, attr)
	assert.Equal(t, attr, media)
}

func TestTokens_DarkSurfacesAreTheGuides(t *testing.T) {
	hex := func(theme, name string) [3]float64 { return tokenValue(t, theme, name) }
	assert.Equal(t, [3]float64{0x0e, 0x0e, 0x0e}, hex("dark", "bone"), "the Dark page is a flat #0e0e0e")
	assert.Equal(t, [3]float64{0x1c, 0x1c, 0x1a}, hex("dark", "surface"), "the Dark face is the opaque #1c1c1a")
	assert.Equal(t, [3]float64{0x26, 0x26, 0x24}, hex("dark", "row-hover"), "the Dark hovered row is #262624")
	assert.Equal(t, [3]float64{0x2a, 0x2a, 0x2a}, hex("dark", "accent-soft"), "the Dark selected face is #2a2a2a")
	assert.Equal(t, hex("dark", "bone"), hex("dark", "letterbox"), "the margin of a video in Dark is --bone, never a pure black")
	// A card / panel / list is the soft glass in Dark (guide C13), the side navigation the floating glass (C10); the opaque --surface is for dense text only.
	dark := block(t, darkAttrOpener)
	for _, want := range []string{"--card: var(--surface-soft);", "--panel: var(--surface-soft);", "--panel-nav: var(--glass-bg);", "--soft-filter: blur(20px) saturate(1.4);", "--soft-border: var(--surface-soft-border);", "--soft-shadow: inset 0 1px 0 var(--surface-soft-highlight);"} {
		assert.Contains(t, dark, want)
	}

	// Light is what it was: no fill on a card, the side navigation is --bone, the margin of a video is black, the hovered row #e7e7e5.
	assert.Equal(t, [3]float64{0xe7, 0xe7, 0xe5}, hex("light", "row-hover"))
	assert.Equal(t, hex("light", "accent-soft"), hex("light", "row-hover"), "the Light hover face did not change")
	assert.Equal(t, hex("light", "bone"), hex("light", "panel-nav"))
	assert.Equal(t, [3]float64{0, 0, 0}, hex("light", "letterbox"))
	assert.Contains(t, block(t, ":root {"), "--panel: transparent;")

	for _, opener := range []string{darkMediaOpener, darkAttrOpener} {
		assert.NotRegexp(t, `(?i)#0{6}\b|#050505|#141414|#141413`, block(t, opener), "no pure black and no old Dark value in %s", opener)
	}
	css := tokensCSS(t)
	assert.NotContains(t, css, "--color-black", "bg-black does not compile: a pure black cannot come back")
	assert.Contains(t, css, "--color-letterbox: var(--letterbox);")
}

// Supporting text on a hovered or selected face is --mute-on-soft, which the guide defines as color-mix(in srgb, var(--mute) 85%, var(--ink)) in both themes: Light #5c5c5e,
// Dark #9c9c9f. --mute is under AA on those faces (Light 4.29:1 on --accent-soft, Dark 4.46:1 on #262624 and 4.22:1 on #2a2a2a); the mix is over it.
func TestTokens_MuteOnSoftIsReadableOnTheFaces(t *testing.T) {
	assert.Contains(t, block(t, ":root {"), "--mute-on-soft: color-mix(in srgb, var(--mute) 85%, var(--ink));", "one definition, in the guide's words")
	for _, opener := range []string{darkMediaOpener, darkAttrOpener} {
		assert.NotContains(t, block(t, opener), "--mute-on-soft", "the Dark blocks do not write a value of their own: the mix follows the --mute and --ink of the theme (%s)", opener)
	}
	assert.Equal(t, [3]float64{0x5c, 0x5c, 0x5e}, tokenValue(t, "light", "mute-on-soft"))
	assert.Equal(t, [3]float64{0x9c, 0x9c, 0x9f}, tokenValue(t, "dark", "mute-on-soft"))
	assert.InDelta(t, 5.39, contrast(tokenValue(t, "light", "mute-on-soft"), tokenValue(t, "light", "accent-soft")), 0.01, "#5c5c5e on the Light selected face #e7e7e5")
	assert.InDelta(t, 5.54, contrast(tokenValue(t, "dark", "mute-on-soft"), tokenValue(t, "dark", "row-hover")), 0.01, "#9c9c9f on the Dark hovered row #262624")
	assert.InDelta(t, 5.24, contrast(tokenValue(t, "dark", "mute-on-soft"), tokenValue(t, "dark", "accent-soft")), 0.01, "#9c9c9f on the Dark selected face #2a2a2a")
	for _, theme := range []string{"light", "dark"} {
		for _, bg := range []string{"row-hover", "accent-soft", "surface", "bone"} {
			assert.GreaterOrEqual(t, contrast(tokenValue(t, theme, "mute-on-soft"), tokenValue(t, theme, bg)), 4.5, "text-mute-on-soft on %s in %s", bg, theme)
		}
		assert.Less(t, contrast(tokenValue(t, theme, "mute"), tokenValue(t, theme, "accent-soft")), 4.5, "the reason --mute-on-soft exists (%s)", theme)
	}
}

// rgba is a colour written as rgb(r g b / a) in a block of tokens.css.
func rgba(t *testing.T, blockText, name string) (rgb [3]float64, alpha float64) {
	t.Helper()
	m := regexp.MustCompile(`--` + name + `:\s*rgb\((\d+) (\d+) (\d+) / ([0-9.]+)\);`).FindStringSubmatch(blockText)
	require.NotNil(t, m, "--%s is an rgb(r g b / a) in the block", name)
	for i := range rgb {
		v, err := strconv.ParseFloat(m[i+1], 64)
		require.NoError(t, err)
		rgb[i] = v
	}
	alpha, err := strconv.ParseFloat(m[4], 64)
	require.NoError(t, err)
	return rgb, alpha
}

// over is the colour of fg at the given opacity laid over the opaque bg.
func over(fg [3]float64, alpha float64, bg [3]float64) [3]float64 {
	var out [3]float64
	for i := range out {
		out[i] = fg[i]*alpha + bg[i]*(1-alpha)
	}
	return out
}

// Glass (guide C10 / C11): what is read on the popover (the help panel) and the toast is --ink; --mute holds on the theme's faces too. They have no scrim, so the page's own faces are behind them. The blur is not
// computed (it only mixes the colours of the same neighbourhood), the see-through fill is. A picture behind the popover / toast is not a face of the theme: the guide's glass (42% of #141412) cannot keep AA for white text
// over a bright picture (2.75:1 over white), which spec/components/color-rules.md §3 says.
func TestTokens_TextOnGlassIsReadableInDark(t *testing.T) {
	dark := block(t, darkAttrOpener)
	fill, alpha := rgba(t, dark, "glass-bg")
	assert.Equal(t, [3]float64{20, 20, 18}, fill, "the guide's glass is rgba(20, 20, 18, 0.42)")
	assert.InDelta(t, 0.42, alpha, 1e-9)
	for _, face := range []string{"bone", "surface", "row-hover", "accent-soft", "border"} {
		popover := over(fill, alpha, tokenValue(t, "dark", face))
		for _, text := range []string{"ink", "mute"} {
			assert.GreaterOrEqual(t, contrast(tokenValue(t, "dark", text), popover), 4.5, "text-%s on the glass of a popover / toast over --%s", text, face)
		}
	}
	// The toast is laid on the same glass; the sticky title of a modal has no fill of its own.
	assert.Contains(t, dark, "--toast-fg: var(--ink);")
	assert.Contains(t, dark, "--toast-bg: var(--glass-bg);")
	assert.Contains(t, dark, "--glass-bar-bg: transparent;")
}

// A modal is read over the page it covers: the scrim, then its own glass. The worst that can be behind it is pure white (a line of white text, a white picture). Its
// text must keep AA there without counting the blur, and that white must be next to invisible against the dark page (Issue #1287: the 42% glass showed the text
// behind it). So the modal has a fill of its own, --glass-modal-bg; the popover and the toast keep the guide's --glass-bg.
func TestTokens_TheModalGlassHidesWhatIsBehind(t *testing.T) {
	dark := block(t, darkAttrOpener)
	fill, alpha := rgba(t, dark, "glass-modal-bg")
	assert.Equal(t, [3]float64{20, 20, 18}, fill, "the guide's glass colour")
	assert.Less(t, alpha, 1.0, "still glass (guide C10)")
	scrim, scrimAlpha := rgba(t, block(t, ":root {"), "scrim")

	overWhite := over(fill, alpha, over(scrim, scrimAlpha, [3]float64{255, 255, 255}))
	for _, text := range []string{"ink", "mute", "mute-on-soft"} {
		assert.GreaterOrEqual(t, contrast(tokenValue(t, "dark", text), overWhite), 4.5, "text-%s on the modal over white", text)
	}
	overPage := over(fill, alpha, over(scrim, scrimAlpha, tokenValue(t, "dark", "bone")))
	assert.LessOrEqual(t, contrast(overWhite, overPage), 1.25, "white behind the modal hardly shows against the page behind it")

	raw, err := os.ReadFile("../../../../static/src/css/glass.css")
	require.NoError(t, err)
	css := string(raw)
	modal := regexp.MustCompile(`(?s)@utility glass-modal \{(.*?)\n\}`).FindStringSubmatch(css)
	require.Len(t, modal, 2, "glass.css has a glass-modal utility")
	assert.Contains(t, modal[1], "background: var(--glass-modal-bg);")
	assert.Contains(t, modal[1], "backdrop-filter: var(--glass-filter);")
	assert.Equal(t, 2, strings.Count(css, "--glass-modal-bg: var(--surface);"), "opaque in both Dark blocks where the browser cannot blur")
	assert.Contains(t, block(t, ":root {"), "--glass-modal-bg: var(--surface);", "Light is what it was")
}

// The glass of Dark is the guide's (tokens.css; the utilities and the fallback are glass.css); where the browser cannot blur it is the opaque --surface (#1c1c1a); Light resolves every glass token to what the part was.
func TestTokens_GlassIsTheGuidesAndFallsBackToTheSurface(t *testing.T) {
	dark := block(t, darkAttrOpener)
	assert.Contains(t, dark, "--glass-border: rgb(255 255 255 / 0.18);")
	assert.Contains(t, dark, "--glass-shadow: inset 0 1px 0 rgb(255 255 255 / 0.28), 0 12px 32px rgb(0 0 0 / 0.35);")
	assert.Contains(t, dark, "--glass-filter: blur(28px) saturate(1.7);")

	raw, err := os.ReadFile("../../../../static/src/css/glass.css")
	require.NoError(t, err)
	css := string(raw)
	supports := css[strings.Index(css, "@supports not ((backdrop-filter: blur(1px)) or (-webkit-backdrop-filter: blur(1px)))"):]
	supports = supports[:strings.Index(supports, "\n}\n")]
	assert.Equal(t, 2, strings.Count(supports, "--glass-bg: var(--surface);"), "both Dark blocks fall back to the opaque --surface")
	assert.Equal(t, 2, strings.Count(supports, "--glass-bar-bg: var(--surface);"))

	light := block(t, ":root {")
	for _, want := range []string{
		"--glass-bg: var(--surface);", "--glass-border: var(--border);", "--glass-shadow: none;", "--glass-filter: none;", "--glass-bar-bg: var(--surface);",
		"--toast-bg: var(--ink);", "--toast-fg: var(--bone);", "--toast-border: none;", "--glass-shadow-modal: 0 1px 2px rgb(0 0 0 / 0.06);",
	} {
		assert.Contains(t, light, want)
	}
	assert.Contains(t, tokensCSS(t), "--shadow-modal: 0 1px 2px rgb(0 0 0 / 0.06);", "the Light modal's shadow is --shadow-modal")
	for _, utility := range []string{"glass", "glass-modal", "glass-bar", "glass-toast", "glass-nav"} {
		assert.Contains(t, css, "@utility "+utility+" {")
	}
	assert.Equal(t, 5, strings.Count(css, "-webkit-backdrop-filter: var(--glass-filter);"), "each glass utility (and glass-nav) says the prefixed property too")
}

// The glass is for what floats (guide C10): the modal's <dialog>, the model picker's <dialog>, the help popover and the toast. A card, a panel, a list, a table, the side
// navigation and the in-flow panel of the picker are the opaque --surface (bg-surface) or the soft glass of a panel (bg-card / bg-panel).
func TestSources_GlassIsOnlyOnFloatingParts(t *testing.T) {
	floating := map[string]bool{
		"molecules/modal/modal.templ":        true,
		"molecules/modelpick/field.templ":    true,
		"molecules/help/help.templ":          true,
		"atoms/toast.templ":                  true,
		"organisms/gentest/inputs.templ":     true,
		"organisms/gentest/refopts.templ":    true,
		"organisms/gentestposes/poses.templ": true,
	}
	glass := regexp.MustCompile(`"[^"]*\bglass(?:-modal|-bar|-toast)?[ "]`)
	found := map[string]bool{}
	require.NoError(t, filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".templ") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel := filepath.ToSlash(strings.TrimPrefix(path, "../"))
		for _, line := range strings.Split(string(src), "\n") {
			if glass.MatchString(line) {
				found[rel] = true
				assert.True(t, floating[rel], "%s uses glass but is not a floating part (modal, popover, toast)", rel)
			}
		}
		return nil
	}))
	for rel := range floating {
		assert.True(t, found[rel], "%s is a floating part and is glass", rel)
	}
	panel, err := os.ReadFile("../molecules/modelpick/panel.templ")
	require.NoError(t, err)
	assert.Contains(t, string(panel), "bg-card", "the in-flow panel of the picker is the soft glass of a panel, not the floating glass")
	assert.NotContains(t, string(panel), "glass")
}

// A close button that sticks to the top of a scrolling <dialog> (a zero-height sticky box with an absolute button) has content passing under it (Issue #1262; guide C10 / C11): a
// ground under it, either a sticky title of the glass-bar kind in the same dialog (the modal: the title of Frame) or a ground of its own that appears only while content is under it (the picker: data-[under=true]:glass-bar, set by model-pick.ts; never a plate that is always there, never the
// see-through soft glass bg-panel). The glass is the dialog's own colour in Light and the blur of the title bar in Dark.
func TestSources_AStickyCloseButtonHasAGround(t *testing.T) {
	sticky := regexp.MustCompile(`class="sticky top-0 z-sticky h-0"[\s\S]*?<button[\s\S]*?class="([^"]*)"`)
	var checked int
	require.NoError(t, filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".templ") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range sticky.FindAllStringSubmatch(string(src), -1) {
			checked++
			ownGround := strings.Contains(m[1], "data-[under=true]:glass-bar") && !strings.Contains(m[1], "bg-surface") && !strings.Contains(m[1], "bg-panel")
			stickyTitle := strings.Contains(string(src), "sticky top-0 z-raised glass-bar")
			assert.True(t, ownGround || stickyTitle, "%s: the close button that sticks over a scrolling body has no ground", path)
		}
		return nil
	}))
	assert.Equal(t, 2, checked, "the modal's and the model picker's dialogs")
}

// The grain of the ground is laid over with mix-blend-mode: overlay, which mixes with what is under it inside the container (a fixed box is a stacking context). A container
// with no ground colour of its own leaves a transparent base, the grain lands as plain white and the ground reads about #191919 instead of #0e0e0e (#1269: median 25, grain
// strength 2.7 measured on the shot). So the container itself paints --bone, and the grain stays overlay.
func TestSources_TheGroundPaintsItsOwnBoneUnderTheGrain(t *testing.T) {
	raw, err := os.ReadFile("../../../../static/src/css/ground.css")
	require.NoError(t, err)
	css := string(raw)
	container := regexp.MustCompile(`(?s)\n\.ground \{(.*?)\n\}`).FindStringSubmatch(css)
	require.Len(t, container, 2, "ground.css has a .ground rule")
	assert.Contains(t, container[1], "background-color: var(--bone);")
	grain := regexp.MustCompile(`(?s)\n\.ground-grain \{(.*?)\n\}`).FindStringSubmatch(css)
	require.Len(t, grain, 2, "ground.css has a .ground-grain rule")
	assert.Contains(t, grain[1], "mix-blend-mode: overlay;")
}

// The Dark brand art is made of the Dark values (#0e0e0e page, #1c1c1a face): no old value (#050505, #141414, #141413) and no pure black survives in a
// static/brand/*-dark.svg (the colour test of the sources reads templ / ts / css, never an SVG).
func TestBrand_DarkSVGsHaveNoOldDarkValue(t *testing.T) {
	files, err := filepath.Glob("../../../../static/brand/*-dark.svg")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	old := regexp.MustCompile(`(?i)#(?:050505|141414|141413|0{6}|0{3})\b|fill="black"|stroke="black"`)
	for _, file := range files {
		raw, err := os.ReadFile(file)
		require.NoError(t, err)
		assert.Empty(t, old.FindAllString(string(raw), -1), "%s has an old Dark value", filepath.Base(file))
	}
	lockup, err := os.ReadFile("../../../../static/brand/lockup-dark.svg")
	require.NoError(t, err)
	assert.Contains(t, string(lockup), `fill="#0e0e0e"`, "the Dark lockup lies on the Dark page")
	assert.Contains(t, string(lockup), `fill="#1c1c1a"`, "the Dark lockup's tile is the Dark face, as the Dark app icons")
}
