package textel

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The standard constraints of every generation prompt: the model draws no text of its own, and leaves room for the
// overlays of editing (see SafeArea).
const (
	NoTextDirective   = "do not add captions, titles, prices or any other overlaid text; only lettering printed on the product itself may appear"
	SafeAreaDirective = "keep faces and key details away from the top and bottom edges, which stay free for overlays"
)

// HasCJK reports whether s holds Japanese, Chinese or Korean characters.
func HasCJK(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool {
		return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
	})
}

var quotedRe = regexp.MustCompile(`「[^「」\n]*」|『[^『』\n]*』|"[^"\n]*"|“[^“”\n]*”|'[^'\n]*'`)

// StripRequired removes on-screen lettering from a text of a generation prompt: quoted Japanese (lettering a model was
// asked to draw), and the required texts themselves. A Japanese product name is replaced by "the product"; a product name
// in Latin letters stays, as it is also what the package says. A text without any of these is returned as it is.
func StripRequired(s string, required []Required) string {
	out := quotedRe.ReplaceAllStringFunc(s, func(q string) string {
		_, open := utf8.DecodeRuneInString(q)
		_, closing := utf8.DecodeLastRuneInString(q)
		inner := q[open : len(q)-closing]
		if HasCJK(inner) || slices.ContainsFunc(required, func(r Required) bool {
			return r.Role != RoleProductName && strings.EqualFold(r.Text, inner)
		}) {
			return ""
		}
		return q
	})
	// The longest first: a short text may be part of a longer one.
	byLength := slices.SortedFunc(slices.Values(required), func(a, b Required) int { return cmp.Compare(len(b.Text), len(a.Text)) })
	for _, r := range byLength {
		n := utf8.RuneCountInString(r.Text)
		switch {
		case r.Role == RoleProductName && HasCJK(r.Text):
			out = strings.ReplaceAll(out, r.Text, "the product")
		case r.Role == RoleProductName:
		// Short ASCII words ("PR", "Buy") are left: they are parts of ordinary words.
		case (HasCJK(r.Text) && n >= 2) || (n >= 3 && strings.ContainsFunc(r.Text, unicode.IsDigit)):
			out = strings.ReplaceAll(out, r.Text, "")
		}
	}
	if out == s {
		return s
	}
	return strings.Join(strings.Fields(out), " ")
}
