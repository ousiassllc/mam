package textel

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Required is a text the video must show (a PR mark, the product name, the price, the call to action, a telop). It is laid
// over the picture in editing and is never given to a generation model to draw. The lettering printed on the product's
// package is none: the reference images reproduce that.
type Required struct {
	Role Role   `json:"role" enum:"pr,product_name,price,cta,body" jsonschema:"pr, product_name, price, cta, body（テロップ）"`
	Text string `json:"text" jsonschema:"画面に正確に載せる文字（1 行、60 文字まで）"`
}

// requiredLabels are how the roles are written in the Brief ("価格: 1,980円"); the first of a role is the one written back.
var requiredLabels = []struct {
	role  Role
	label string
}{
	{RolePR, "PR表記"}, {RolePR, "PR"}, {RoleProductName, "商品名"}, {RolePrice, "価格"},
	{RoleCTA, "CTA"}, {RoleBody, "テロップ"},
}

// Label is how the role is written in the Brief.
func (r Required) Label() string {
	for _, l := range requiredLabels {
		if l.role == r.Role {
			return l.label
		}
	}
	return string(r.Role)
}

// FormatRequired writes the texts one per line as "役割: 文言".
func FormatRequired(rs []Required) string {
	lines := make([]string, len(rs))
	for i, r := range rs {
		lines[i] = r.Label() + ": " + r.Text
	}
	return strings.Join(lines, "\n")
}

// parseLine reads "役割: 文言" (a full-width colon works too).
func parseLine(line string) (Required, bool) {
	i := strings.IndexAny(line, ":：")
	if i < 0 {
		return Required{}, false
	}
	_, size := utf8.DecodeRuneInString(line[i:])
	label, text := strings.TrimSpace(line[:i]), CleanCaption(line[i+size:])
	for _, l := range requiredLabels {
		if strings.EqualFold(label, l.label) && text != "" {
			return Required{Role: l.role, Text: text}, true
		}
	}
	return Required{}, false
}

// ParseRequired reads the list the user wrote, one "役割: 文言" per line; empty lines are skipped.
func ParseRequired(text string) ([]Required, error) {
	var out []Required
	for line := range strings.SplitSeq(text, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		r, ok := parseLine(line)
		switch {
		case !ok:
			return nil, errors.New("1 行に 1 件ずつ「役割: 文言」の形で入力してください（役割: PR表記・商品名・価格・CTA・テロップ）")
		case utf8.RuneCountInString(r.Text) > MaxTextRunes:
			return nil, fmt.Errorf("文言は %d 文字以内にしてください", MaxTextRunes)
		}
		out = append(out, r)
	}
	if len(out) > MaxElements {
		return nil, fmt.Errorf("必須テキストは %d 件までです", MaxElements)
	}
	return out, nil
}

// StatedRequired are the "役割: 文言" lines of a chat message; the other lines are not read.
func StatedRequired(message string) []Required {
	var out []Required
	for line := range strings.SplitSeq(message, "\n") {
		if r, ok := parseLine(line); ok && utf8.RuneCountInString(r.Text) <= MaxTextRunes {
			out = append(out, r)
		}
	}
	return out
}

// MergeRequired adds the newly stated texts to current: a role other than the telop holds one text, so the newer one
// replaces it; telops are added. The result never exceeds MaxElements.
func MergeRequired(current, stated []Required) []Required {
	out := slices.Clone(current)
	for _, r := range stated {
		i := slices.IndexFunc(out, func(c Required) bool { return c.Role == r.Role && (r.Role != RoleBody || c.Text == r.Text) })
		switch {
		case i >= 0:
			out[i] = r
		case len(out) < MaxElements:
			out = append(out, r)
		}
	}
	return out
}
