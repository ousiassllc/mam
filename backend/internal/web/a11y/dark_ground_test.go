package a11y_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The soft glass, the ground and the floating navigation of Dark (guide C10 / C13 and §1 "ダーク背景"). Like dark_surfaces_test.go they read static/src/css (tokens-dark.css, glass.css, ground.css).

// The soft glass of the guide (C13): a card, a panel and a list in Dark are rgba(20, 20, 18, .55), blur(20px) saturate(1.4), an edge .10 and a top highlight .05, with no drop shadow; denser (.55 > .42)
// and weaker in the edge (.10 < .18) and the highlight (.05 < .28) than the floating glass. The opaque dense faces have the edge .08 and the highlight .04. Light has no fill on a panel and keeps the white card.
func TestTokens_SoftGlassIsTheGuides(t *testing.T) {
	for _, opener := range []string{darkMediaOpener, darkAttrOpener} {
		dark := block(t, opener)
		fill, alpha := rgba(t, dark, "surface-soft")
		assert.Equal(t, [3]float64{20, 20, 18}, fill)
		assert.InDelta(t, 0.55, alpha, 1e-9)
		_, edge := rgba(t, dark, "surface-soft-border")
		_, highlight := rgba(t, dark, "surface-soft-highlight")
		_, glassEdge := rgba(t, dark, "glass-border")
		assert.InDelta(t, 0.10, edge, 1e-9)
		assert.InDelta(t, 0.05, highlight, 1e-9)
		assert.Less(t, edge, glassEdge)
		_, denseEdge := rgba(t, dark, "surface-border")
		_, denseHighlight := rgba(t, dark, "surface-highlight")
		assert.InDelta(t, 0.08, denseEdge, 1e-9)
		assert.InDelta(t, 0.04, denseHighlight, 1e-9)
		assert.NotContains(t, dark, "--soft-shadow: inset 0 1px 0 var(--surface-soft-highlight), ", "no drop shadow on the soft glass")
	}
	// What is read on the soft glass (guide C13): --ink 7:1 and --mute 4.5:1 over the brightest point of the ground's light (#212121, the light's centre) and over the plain page.
	dark := block(t, darkAttrOpener)
	fill, alpha := rgba(t, dark, "surface-soft")
	for _, behind := range [][3]float64{{0x21, 0x21, 0x21}, tokenValue(t, "dark", "bone")} {
		glass := over(fill, alpha, behind)
		assert.GreaterOrEqual(t, contrast(tokenValue(t, "dark", "ink"), glass), 7.0)
		assert.GreaterOrEqual(t, contrast(tokenValue(t, "dark", "mute"), glass), 4.5)
	}
	light := block(t, ":root {")
	for _, want := range []string{"--card: var(--surface);", "--panel: transparent;", "--soft-filter: none;", "--soft-shadow: none;", "--dense-ring: none;", "--ground-display: none;", "--nav-inset: 0px;", "--nav-border-width: 0 1px 0 0;", "--panel-nav: var(--bone);"} {
		assert.Contains(t, light, want, "Light is what it was")
	}
}

// Where the browser cannot blur, the soft glass and the navigation fall back to the opaque --surface with the weak edge and highlight (guide C13).
func TestSoftGlass_FallsBackToTheOpaqueSurface(t *testing.T) {
	raw, err := os.ReadFile("../../../../static/src/css/glass.css")
	require.NoError(t, err)
	css := string(raw)
	supports := css[strings.Index(css, "@supports not"):]
	supports = supports[:strings.Index(supports, "\n}\n")]
	for _, want := range []string{"--card: var(--surface);", "--panel: var(--surface);", "--panel-nav: var(--surface);", "--soft-border: var(--surface-border);", "--soft-shadow: inset 0 1px 0 var(--surface-highlight);", "--nav-border: var(--surface-border);"} {
		assert.Equal(t, 2, strings.Count(supports, want), "both Dark blocks: %s", want)
	}
}

// The ground of Dark (guide §1 "ダーク背景"): the flat --bone with five layers over it (the lights at the top right and bottom left, the two fades, the grain), fixed, no pointer events, not at z-index -1; Light draws none.
func TestGround_IsTheGuidesFiveLayers(t *testing.T) {
	raw, err := os.ReadFile("../../../../static/src/css/ground.css")
	require.NoError(t, err)
	css := string(raw)
	for _, want := range []string{
		"top: -33%;", "right: -25%;", "width: 120vh;", "opacity: 0.18;", "transparent 60%",
		"bottom: -33%;", "left: -25%;", "width: 100vh;", "opacity: 0.1;", "transparent 65%",
		"filter: blur(64px);", "height: 40px;", "height: 48px;",
		"baseFrequency='0.9'", "numOctaves='2'", "stitchTiles='stitch'", "0 0 0 0.7 0", "mix-blend-mode: overlay;", "opacity: 0.13;", "160px 160px",
		"position: fixed;", "pointer-events: none;", "display: var(--ground-display);",
	} {
		assert.Contains(t, css, want)
	}
	assert.NotRegexp(t, `z-index:\s*-1`, css)
	for _, opener := range []string{darkMediaOpener, darkAttrOpener} {
		dark := block(t, opener)
		for _, want := range []string{"--ground-display: block;", "--ground-glow-top: rgb(245 245 244 / 0.45);", "--ground-glow-bottom: rgb(245 245 244 / 0.4);", "--ground-fade-top: rgb(14 14 14 / 0.85);", "--ground-fade-bottom: rgb(14 14 14 / 0.9);"} {
			assert.Contains(t, dark, want)
		}
	}
	layout, err := os.ReadFile("../layout/app_layout.templ")
	require.NoError(t, err)
	assert.Contains(t, string(layout), "@Ground()")
	assert.Contains(t, string(layout), `<div class="relative flex min-h-screen">`, "the shell lies over the ground")
}

// The side navigation floats (guide C10): glass, inset from the screen edges so that the ground shows around it (a margin between the edge and the face).
func TestSidenav_IsGlassAndInsetFromTheScreenEdge(t *testing.T) {
	raw, err := os.ReadFile("../organisms/sidenav/nav.templ")
	require.NoError(t, err)
	assert.Contains(t, string(raw), "bg-panel-nav glass-nav")
	assert.Equal(t, "0.5rem", regexp.MustCompile(`--nav-inset:\s*([0-9.a-z]+);`).FindStringSubmatch(block(t, darkAttrOpener))[1])
}
