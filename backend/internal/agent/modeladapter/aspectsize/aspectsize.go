// Package aspectsize maps an aspect ratio to the image size each image model takes. Every domain.BriefAspectRatios
// entry must get a size of its own (aspectsize_test.go fails when one does not).
package aspectsize

import (
	"cmp"
	"strconv"
	"strings"

	"github.com/ousiassllc/mam/backend/internal/domain"
)

var flux = map[string][2]int{
	domain.AspectRatio16x9: {1344, 768}, domain.AspectRatio9x16: {768, 1344}, domain.AspectRatio1x1: {1024, 1024},
}

// Parse reads an aspect ratio "W:H" of positive integers; anything else is domain.DefaultAspectRatio.
func Parse(aspect string) (w, h int) {
	ws, hs, _ := strings.Cut(aspect, ":")
	w, werr := strconv.Atoi(ws)
	h, herr := strconv.Atoi(hs)
	if werr != nil || herr != nil || w <= 0 || h <= 0 {
		return Parse(domain.DefaultAspectRatio)
	}
	return w, h
}

// OpenAI is the size (WxH) gpt-image takes for the aspect ratio. It has one size per orientation, so a ratio such as
// 3:4 gets the portrait size and 4:3 the landscape one.
func OpenAI(aspect string) string {
	switch w, h := Parse(aspect); {
	case w < h:
		return "1024x1536"
	case w > h:
		return "1536x1024"
	}
	return "1024x1024"
}

// Flux is the width and height FLUX.2 takes for the aspect ratio. A ratio the table lacks gets the size of
// domain.DefaultAspectRatio.
func Flux(aspect string) (width, height int) {
	size := cmp.Or(flux[aspect], flux[domain.DefaultAspectRatio])
	return size[0], size[1]
}
