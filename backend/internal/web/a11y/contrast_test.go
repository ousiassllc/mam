package a11y_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/web/a11y/uisrc"
)

// text-neutral-500 (#737373) is 3.78:1 on the neutral-900 cards and 4.18:1 on the neutral-950 page:
// under the 4.5:1 of WCAG 1.4.3. Supporting text is text-mute (#784).
func TestSources_NoTextOfNeutral500(t *testing.T) {
	roots := map[string]string{"..": ".templ", "../../../../static/src/components": ".ts"}
	checked := 0
	for root, ext := range roots {
		require.NoError(t, filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ext) || strings.HasSuffix(path, ".wtest.ts") || strings.HasSuffix(path, ".test.ts") {
				return err
			}
			src, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checked++
			assert.NotContains(t, string(src), "text-neutral-500", path)
			return nil
		}))
	}
	assert.Greater(t, checked, 50, "the walk found the sources")
}

// --mute is the colour of supporting text (text-mute), so it needs 4.5:1 (WCAG 1.4.3) on the surface card and on the bone page in both
// themes. The Light value is the guide's #6b6b6e (5.31:1 on white, 4.87:1 on bone; the earlier #8b8b8e was 3.40:1 / 3.11:1) and the Dark one stays #8b8b8e (#1159).
func TestTokens_MuteIsReadableSupportingText(t *testing.T) {
	guide := map[string][3]float64{"light": {0x6b, 0x6b, 0x6e}, "dark": {0x8b, 0x8b, 0x8e}}
	for theme, want := range guide {
		assert.Equal(t, want, tokenValue(t, theme, "mute"), "--mute of the %s theme is the guide's", theme)
		for _, bg := range []string{"surface", "bone", "field"} {
			assert.GreaterOrEqual(t, contrast(tokenValue(t, theme, "mute"), tokenValue(t, theme, bg)), 4.5, "text-mute on %s in the %s theme", bg, theme)
		}
	}
}

// A text over a see-through fill (the /70 of spec/components/color-rules.md §4) lies on a colour that the picture or the lane under it decides, so the text
// does not sit on the fill: it has a chip of its own, text-ink on bg-surface, and the pair is AA (4.5:1) in both themes (the number of a picked part of a take,
// mam-take-comparator). The pair it replaces, text-bone on bg-success/70, was 3.6:1 in the Light theme (#1201).
func TestOverlayNumberChipIsReadableInBothThemes(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		assert.GreaterOrEqual(t, contrast(tokenValue(t, theme, "ink"), tokenValue(t, theme, "surface")), 4.5, "text-ink on bg-surface in the %s theme", theme)
	}
	src, err := os.ReadFile("../../../../static/src/components/take-comparator/mam-take-comparator.ts")
	require.NoError(t, err)
	picked := regexp.MustCompile(`class="([^"]*bg-success/70[^"]*)"`).FindStringSubmatch(string(src))
	require.NotNil(t, picked, "the picked part of a take is drawn with bg-success/70")
	assert.NotRegexp(t, `\btext-(bone|ink|mute|accent)\b`, picked[1], "the number is on its own chip, not on the see-through fill")
}

// The hint of an empty field (::placeholder) is --mute at full opacity: Tailwind's preflight leaves it at currentcolor 50%, 3.8:1 on --bone in the Light
// theme. The rule is read from tokens.css, since a stylesheet is not rendered here (#1204).
func TestTokens_PlaceholderIsMute(t *testing.T) {
	raw, err := os.ReadFile("../../../../static/src/css/tokens.css")
	require.NoError(t, err)
	rule := regexp.MustCompile(`(?s)::placeholder\s*\{([^}]*)\}`).FindStringSubmatch(string(raw))
	require.NotNil(t, rule, "tokens.css styles ::placeholder")
	assert.Regexp(t, `color:\s*var\(--mute\)\s*;`, rule[1])
	assert.Regexp(t, `opacity:\s*1\s*;`, rule[1])
	for _, theme := range []string{"light", "dark"} {
		for _, bg := range []string{"surface", "bone", "field"} {
			assert.GreaterOrEqual(t, contrast(tokenValue(t, theme, "mute"), tokenValue(t, theme, bg)), 4.5, "a placeholder on %s in the %s theme", bg, theme)
		}
	}
}

// The rule of a reply excerpt on the user's bubble (bg-accent-soft): in Dark --border is that fill, so --rule-on-soft is 3:1 or more on it;
// in Light it is --border as it was (Issue #1256).
func TestTokens_RuleOnSoftShowsOnTheSelectedFaceInDark(t *testing.T) {
	assert.Equal(t, tokenValue(t, "light", "border"), tokenValue(t, "light", "rule-on-soft"), "Light is unchanged")
	assert.GreaterOrEqual(t, contrast(tokenValue(t, "dark", "rule-on-soft"), tokenValue(t, "dark", "accent-soft")), 3.0, "Dark")
}

// A warning's words on a soft face take --warning-on-soft (mam's rule, color-rules.md §3): the 10% warning tint over --surface, --bone or --accent-soft, and
// --accent-soft / --row-hover as they are, are AA (4.5:1) in both themes. --warning itself falls short on the tint in Light, which is the reason for the token.
func TestTokens_WarningOnSoftIsReadableOnEverySoftFace(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		text := tokenValue(t, theme, "warning-on-soft")
		for _, face := range []string{"surface", "bone", "accent-soft"} {
			tint := over(tokenValue(t, theme, "warning"), 0.1, tokenValue(t, theme, face))
			assert.GreaterOrEqual(t, contrast(text, tint), 4.5, "text-warning-on-soft on bg-warning/10 over --%s in %s", face, theme)
		}
		for _, face := range []string{"accent-soft", "row-hover"} {
			assert.GreaterOrEqual(t, contrast(text, tokenValue(t, theme, face)), 4.5, "text-warning-on-soft on --%s in %s", face, theme)
		}
	}
	tint := over(tokenValue(t, "light", "warning"), 0.1, tokenValue(t, "light", "accent-soft"))
	assert.Less(t, contrast(tokenValue(t, "light", "warning"), tint), 4.5, "the reason --warning-on-soft exists")
}

// No text on the 10% warning tint is --warning: it takes --warning-on-soft. An icon or an edge stays --warning.
func TestSources_WarningTintTextIsOnSoft(t *testing.T) {
	plain := regexp.MustCompile(`(?:^|[^\w-])text-warning(?:[^\w-]|$)`)
	for _, path := range uisrc.ColorSources(t) {
		src, err := os.ReadFile(path)
		require.NoError(t, err)
		for n, line := range strings.Split(string(src), "\n") {
			if strings.Contains(line, "bg-warning/10") {
				assert.NotRegexp(t, plain, line, "%s:%d: text on bg-warning/10 is text-warning-on-soft", path, n+1)
			}
		}
	}
}
