package textel

import (
	"slices"
	"strings"
	"unicode"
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

// Without is line with part taken out of it, case and spaces not counting. A part shorter than a text that counts
// inside a longer one (containedRunes) is taken out only when it is the whole line.
func Without(line, part string) string {
	rs := []rune(line)
	var seen []rune // line as squash reads it
	var at []int    // the place in rs of each rune of seen
	for i, r := range rs {
		if !unicode.IsSpace(r) {
			seen, at = append(seen, unicode.ToLower(r)), append(at, i)
		}
	}
	need := squash(part)
	n := utf8.RuneCountInString(need)
	i := strings.Index(string(seen), need)
	if n == 0 || i < 0 || n < containedRunes && n != len(seen) {
		return line
	}
	i = utf8.RuneCountInString(string(seen)[:i])
	return strings.TrimSpace(string(rs[:at[i]]) + " " + string(rs[at[i+n-1]+1:]))
}

// Written reports whether one of the elements already shows line, as Covers tells.
func Written(line string, elements []Element) bool {
	return slices.ContainsFunc(elements, func(e Element) bool { return Covers(Required{Text: e.Text}, line) })
}

// Covers reports whether laying r over a clip shows line: line is its text, or a part of it long enough not to be a
// chance word. Case and spaces do not count, as in Shown.
func Covers(r Required, line string) bool {
	need, part := squash(r.Text), squash(line)
	return part != "" && (part == need || utf8.RuneCountInString(part) >= containedRunes && strings.Contains(need, part))
}
