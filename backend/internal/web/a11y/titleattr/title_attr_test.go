package titleattr_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/web/a11y/uisrc"
)

// The browser's own `title` bubble cannot be read with the keyboard or by touch: a text is a `data-tooltip` (the shared
// tooltip, spec/components/shared-ui-parts.md §11) or is on the page. The name of an <iframe> is the one `title` there is.
var (
	iframeElement = regexp.MustCompile(`(?s)<iframe\b.*?</iframe>`)
	titleAttrs    = map[string]*regexp.Regexp{
		"an HTML attribute":            regexp.MustCompile(`(^|[\s.?])title=["{$]`),
		"templ.Attributes":             regexp.MustCompile(`(Attributes\{.*"title"\s*:|^\s*"title"\s*:|\["title"\]\s*=[^=])`),
		"a title set by a script (TS)": regexp.MustCompile(`((set|toggle)Attribute\(\s*['"]title['"]|\.title\s*=[^=])`),
	}
)

// The JSON of a refused request has a "title" (RFC 9457), which is no attribute.
func isProblemJSON(line string) bool { return strings.Contains(line, "gin.H{") }

func TestSources_HaveNoTitleAttribute(t *testing.T) {
	for _, file := range uisrc.ColorSources(t) {
		if strings.HasSuffix(file, ".css") {
			continue
		}
		raw, err := os.ReadFile(file)
		assert.NoError(t, err)
		src := iframeElement.ReplaceAllString(string(raw), "")
		for i, line := range strings.Split(src, "\n") {
			for form, re := range titleAttrs {
				if !isProblemJSON(line) {
					assert.False(t, re.MatchString(line), "%s:%d uses %s: use data-tooltip\n%s", file, i+1, form, strings.TrimSpace(line))
				}
			}
		}
	}
}

// The patterns of the check above: each form that would bring the bubble back is found, and the look-alikes are not.
func TestSources_TitlePatternsFindEveryForm(t *testing.T) {
	found := func(line string) bool {
		for _, re := range titleAttrs {
			if re.MatchString(line) {
				return true
			}
		}
		return false
	}
	for _, line := range []string{
		`<span title="x">`, `	title={ label }`, `    title=${label}`, `<input .title=${label}/>`,
		`templ.Attributes{"type": "button", "title": note}`, `		"title": n.Hint,`, `b.Attrs["title"] = "x"`,
		`button.setAttribute('title', label);`, `el.title = label;`,
	} {
		assert.True(t, found(line), line)
	}
	for _, line := range []string{
		`<span data-tooltip="x">`, `data-prompt-weight-title="x"`, `const title = 'x';`, `if (el.title === 'x')`,
		`return { level: l, title: data.label };`, `"name": "title",`, `c.PostForm("title")`,
	} {
		assert.False(t, found(line), line)
	}
}
