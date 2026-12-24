package texttest_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/web/a11y/uisrc"
)

var (
	fieldNameOpen = regexp.MustCompile(`<(label|legend)\b((?:[^<>"'{$]|"[^"]*"|'[^']*'|\{[^}]*\}|\$\{[^}]*\}|\$)*?)>`)
	spanOpen      = regexp.MustCompile(`<span\b([^<>]*)>`)
	// A label that holds a choice says the words of the choice, not the name of a field: a checkbox, a radio, a switch or a card that is chosen.
	choiceInside = regexp.MustCompile(`@atoms\.(?:Choice|Switch)\(|@choice\(|type="(?:checkbox|radio)"|type=\{ kind \}|class="peer sr-only"`)
)

// notAFieldName says whether a <label> is not the name of a field: hidden, itself the thing that is pressed (cursor-pointer: a button or drop zone that
// opens the file dialog, a card, the mark of a card's hidden checkbox), or the words of a choice.
func notAFieldName(attrs, inner string) bool {
	return classesOf(attrs)["sr-only"] || strings.Contains(attrs, "cursor-pointer") || strings.Contains(attrs, "ButtonClass(") || choiceInside.MatchString(inner)
}

// The name of a field (the <label> of an input, a select, a textarea or a file, and the <legend> of a set of fields) is 12px, Regular and --mute (or
// --mute-on-soft), one way on every screen (#1220). The class is on the label itself or on the <span> of it that holds the name. That a field or a
// description under it does not become 12px with it is TestSources_TextToReadIsNot12pxByInheritance.
func TestSources_FieldNamesAre12pxAndMute(t *testing.T) {
	for _, path := range uisrc.ColorSources(t) {
		if strings.HasSuffix(path, ".css") || strings.HasSuffix(path, ".go") {
			continue
		}
		raw, err := os.ReadFile(path)
		require.NoError(t, err)
		src := string(raw)
		for _, m := range fieldNameOpen.FindAllStringSubmatchIndex(src, -1) {
			tag, attrs := src[m[2]:m[3]], src[m[4]:m[5]]
			end := strings.Index(src[m[1]:], "</"+tag+">")
			if end < 0 {
				continue // `<label>` written in a comment
			}
			inner := src[m[1] : m[1]+end]
			if tag == "legend" && classesOf(attrs)["sr-only"] || tag == "label" && notAFieldName(attrs, inner) {
				continue
			}
			name := classesOf(attrs)
			if tag == "label" && !sized(name) {
				for _, span := range spanOpen.FindAllStringSubmatch(inner, -1) {
					if c := classesOf(span[1]); sized(c) {
						name = c
						break
					}
				}
			}
			line := strings.Count(src[:m[0]], "\n") + 1
			assert.True(t, name["text-xs"] && (name["text-mute"] || name["text-mute-on-soft"]) && !name["font-semibold"],
				"%s:%d: the name in <%s> is text-xs text-mute (or text-mute-on-soft), Regular (#1220)", path, line, tag)
		}
	}
}

func sized(classes map[string]bool) bool {
	for c := range classes {
		if sizeClasses[c] {
			return true
		}
	}
	return false
}
