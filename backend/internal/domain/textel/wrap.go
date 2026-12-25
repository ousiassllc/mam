package textel

import (
	"strings"
	"unicode"
)

// The Japanese line breaking rules (kinsoku) Wrap keeps to.
const (
	// noLineStart may not begin a line: closing brackets, punctuation, separators, small kana and the long vowel mark.
	noLineStart = "、。，．・：；？！／…‥ー々ぁぃぅぇぉっゃゅょゎァィゥェォッャュョヮ）］｝〕〉》」』】％,.:;?!/)]}%"
	// noLineEnd may not end a line: opening brackets and currency signs.
	noLineEnd = "（［｛〔〈《「『【¥￥$([{"
	// breakAfter ends a phrase: a line breaks well after one of these, or before an opening bracket.
	breakAfter  = " 、。，．・：；？！／…）］｝〕〉》」』】"
	breakBefore = " （［｛〔〈《「『【"
)

// Wrap breaks text into lines of at most width characters (a wide character counts as one). A line
// ends at a space or at the end of a phrase when there is one in the last half of it, never between
// the characters of a Latin word or a number while another place will do, and never so that a line
// starts or ends with a character the Japanese line breaking rules forbid there.
func Wrap(text string, width int) string {
	rs := []rune(text)
	var lines []string
	for len(rs) > width {
		cut := breakAt(rs, width)
		lines = append(lines, strings.TrimSpace(string(rs[:cut])))
		rs = []rune(strings.TrimSpace(string(rs[cut:])))
	}
	if len(rs) > 0 {
		lines = append(lines, string(rs))
	}
	return strings.Join(lines, "\n")
}

// breakAt is how many runes of rs (longer than width) the next line takes.
func breakAt(rs []rune, width int) int {
	for j := width; j > width/2; j-- {
		if (strings.ContainsRune(breakAfter, rs[j-1]) || strings.ContainsRune(breakBefore, rs[j])) && mayBreak(rs, j) {
			return j
		}
	}
	for j := width; j > 0; j-- {
		if mayBreak(rs, j) {
			return j
		}
	}
	return width // one word or a run of punctuation longer than the line
}

// mayBreak reports whether a line may end before rs[j].
func mayBreak(rs []rune, j int) bool {
	before, after := rs[j-1], rs[j]
	if after == ' ' {
		return true
	}
	return !strings.ContainsRune(noLineStart, after) && !strings.ContainsRune(noLineEnd, before) && !inWord(before, after)
}

// inWord reports whether a and b are parts of one Latin word or number ("1,280").
func inWord(a, b rune) bool {
	latin := func(r rune) bool { return r < unicode.MaxLatin1 && (unicode.IsLetter(r) || unicode.IsDigit(r)) }
	return latin(b) && (latin(a) || a == ',' || a == '.')
}
