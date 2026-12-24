package overlay

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

// TestLayoutCaption_DrawsAMaxLengthCaptionWhole is the regression test of Issue #688: a caption of
// textel.MaxCaptionRunes characters was cut with an ellipsis on the vertical and square pictures.
func TestLayoutCaption_DrawsAMaxLengthCaptionWhole(t *testing.T) {
	texts := map[string]string{
		"wide":   strings.Repeat("あ", textel.MaxCaptionRunes),
		"spaced": strings.TrimSpace(strings.Repeat("word ", textel.MaxCaptionRunes/5)),
		"words":  strings.TrimSpace(strings.Repeat("abcdefghi ", textel.MaxCaptionRunes/10)),
	}
	sizes := []struct {
		name string
		w, h int
	}{
		{"16:9", 1920, 1080}, {"9:16", 1080, 1920}, {"1:1", 1080, 1080}, {"4:5", 1080, 1350},
		{"9:16 720p", 720, 1280}, {"9:16 480p", 480, 854}, {"16:9 draft", 320, 180},
	}
	for tn, text := range texts {
		for _, sz := range sizes {
			t.Run(tn+" "+sz.name, func(t *testing.T) {
				size, wrapped := layoutCaption(text, sz.w, sz.h)

				assert.NotContains(t, wrapped, "…")
				assert.Equal(t, noSpace(text), noSpace(wrapped), "no character is lost")
				assert.LessOrEqual(t, strings.Count(wrapped, "\n")+1, captionMaxLines)
				for _, line := range strings.Split(wrapped, "\n") {
					assert.LessOrEqual(t, len([]rune(line))*size, int(float64(sz.w)*captionWidthShare), "a line fits the picture")
				}
			})
		}
	}
}

// noSpace is s without any whitespace: where a caption was broken does not matter.
func noSpace(s string) string { return strings.Join(strings.Fields(s), "") }

func TestLayoutCaption_KeepsTheShortSideSizeWhenTheTextFits(t *testing.T) {
	size, wrapped := layoutCaption("朝が来た", 1080, 1920)

	assert.Equal(t, 72, size)
	assert.Equal(t, "朝が来た", wrapped)
}
