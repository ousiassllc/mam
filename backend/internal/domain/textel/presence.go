package textel

import (
	"strings"
	"unicode/utf8"
)

// containedRunes is how long a required text has to be to count as shown inside a longer text of another role: a
// short one ("PR") is otherwise found inside unrelated words.
const containedRunes = 4

// Shown reports whether the clip with this caption and these elements writes the required text. Spaces, line breaks and
// letter case do not matter.
func Shown(r Required, caption string, elements []Element) bool {
	need := squash(r.Text)
	long := utf8.RuneCountInString(need) >= containedRunes
	holds := func(text string, contained bool) bool {
		text = squash(text)
		return text == need || (contained && strings.Contains(text, need))
	}
	for _, e := range elements {
		if holds(e.Text, long || e.Role == r.Role) {
			return true
		}
	}
	return holds(caption, long)
}

func squash(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }

// Covers reports whether laying r over a clip shows line: line is its text, or a part of it long enough not to be a
// chance word. Case and spaces do not count, as in Shown.
func Covers(r Required, line string) bool {
	need, part := squash(r.Text), squash(line)
	return part != "" && (part == need || utf8.RuneCountInString(part) >= containedRunes && strings.Contains(need, part))
}
