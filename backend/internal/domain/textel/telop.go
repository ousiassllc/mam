package textel

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// telopLabels are the speaker labels of a script line that is written on the screen and not spoken.
var telopLabels = []string{"テロップ", "字幕", "字幕テロップ", "telop", "caption", "subtitle"}

// ParseTelop reads a script line "テロップ: 文言" (a full-width colon works too).
func ParseTelop(line string) (string, bool) {
	i := strings.IndexAny(line, ":：")
	if i < 0 || !slices.Contains(telopLabels, strings.ToLower(strings.TrimSpace(line[:i]))) {
		return "", false
	}
	_, size := utf8.DecodeRuneInString(line[i:])
	text := strings.TrimSpace(line[i+size:])
	return text, text != ""
}
