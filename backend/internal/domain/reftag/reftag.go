// Package reftag reads the tags of a Reference Library entry (spec/spec.md §10.1).
package reftag

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// Limits of the tags of an entry.
const (
	Max      = 10
	MaxRunes = 30
)

// Parse splits the tag input of the form at commas, whitespace and 、, drops empty and repeated
// tags (ignoring case) and checks the limits.
func Parse(input string) ([]string, error) {
	fields := strings.FieldsFunc(input, func(r rune) bool {
		return r == ',' || r == '、' || r == '，' || r == ' ' || r == '\t' || r == '\n' || r == '　'
	})
	tags := []string{}
	for _, f := range fields {
		if slices.ContainsFunc(tags, func(t string) bool { return strings.EqualFold(t, f) }) {
			continue
		}
		if utf8.RuneCountInString(f) > MaxRunes {
			return nil, fmt.Errorf("tag %q is longer than %d characters", f, MaxRunes)
		}
		tags = append(tags, f)
	}
	if len(tags) > Max {
		return nil, fmt.Errorf("more than %d tags", Max)
	}
	return tags, nil
}
