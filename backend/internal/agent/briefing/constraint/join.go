package constraint

import (
	"slices"
	"strings"
)

// Join holds the items of both "・"-separated constraint lists: the labels in the order of Labels, then the stated
// refusals ("暴力は出さない") in the order they came.
func Join(a, b string) string {
	items := strings.Split(a+"・"+b, "・")
	joined := slices.DeleteFunc(slices.Clone(Labels), func(l string) bool { return !slices.Contains(items, l) })
	for _, item := range items {
		if item != "" && !slices.Contains(joined, item) && !slices.Contains(Labels, item) {
			joined = append(joined, item)
		}
	}
	return strings.Join(joined, "・")
}
