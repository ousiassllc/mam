package chatgptimage_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/agent/modeladapter"
)

// The Codex endpoint ignores the tool's size, so the shape must be in the prompt as well as in the size (Issue #1320).
func TestGenerateImage_SendsTheAspectRatioAsSizeAndInThePrompt(t *testing.T) {
	const portrait, landscape = "portrait (taller than wide)", "landscape (wider than tall)"
	cases := []struct {
		aspect, size, canvas string
	}{
		{"9:16", "1024x1536", "9:16 aspect ratio, " + portrait},
		{"16:9", "1536x1024", "16:9 aspect ratio, " + landscape},
		{"1:1", "1024x1024", "1:1 aspect ratio, square"},
		{"3:4", "1024x1536", "3:4 aspect ratio, " + portrait},
		{"4:3", "1536x1024", "4:3 aspect ratio, " + landscape},
		{"", "1536x1024", "16:9 aspect ratio, " + landscape},
	}
	for _, tc := range cases {
		t.Run(tc.aspect, func(t *testing.T) {
			c := newCodex(t, func(w http.ResponseWriter, _ http.Flusher) { data(w, imageDone("png")) })
			_, err := generate(c, &source{}, modeladapter.ImageRequest{Prompt: "a red fox", AspectRatio: tc.aspect})
			require.NoError(t, err)
			tool := c.body["tools"].([]any)[0].(map[string]any)
			assert.Equal(t, tc.size, tool["size"])
			parts := c.body["input"].([]any)[0].(map[string]any)["content"].([]any)
			assert.Equal(t, "a red fox\n\nCanvas: the whole image must have a "+tc.canvas+".", parts[0].(map[string]any)["text"])
		})
	}
}
