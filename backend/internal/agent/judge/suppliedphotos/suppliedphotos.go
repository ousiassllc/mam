// Package suppliedphotos shows the AI Video Judge the photos the client supplied, so that a product is judged against the original
// and not only against the generated Reference Pack (spec/spec.md §10.2).
package suppliedphotos

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/ousiassllc/mam/backend/internal/agent/imagematch"
	"github.com/ousiassllc/mam/backend/internal/agent/llm"
)

// maxPhotos bounds how many supplied photos the Judge is shown.
const maxPhotos = 4

// Load reads the first photos of ids that can be read; read gives the file of an asset.
func Load(ids []string, read func(assetID string) (mimeType string, data []byte, ok bool)) []llm.Image {
	var out []llm.Image
	for _, id := range ids {
		if len(out) == maxPhotos {
			break
		}
		if mime, data, ok := read(id); ok {
			mime, data = imagematch.Fit(mime, data) // the vendors refuse large files
			out = append(out, llm.Image{MimeType: mime, Data: data, Caption: fmt.Sprintf("Supplied photo %d (original material of the client)", len(out)+1)})
		}
	}
	return out
}

// Note tells the Judge what the n supplied photos are for ("" when there is none).
func Note(n int) string {
	if n == 0 {
		return ""
	}
	return "\n\nSUPPLIED PHOTOS: the client's original material is attached and labelled \"Supplied photo N\". When the product appears, judge product_geometry, product_accuracy and logo_text_accuracy against these photos, " +
		"also when a generated reference image differs from them: compare shape, proportions, colours, logo and label text, not composition or background."
}

// Ask calls ask with the photos. A provider that refuses the request as a bad or too large one may refuse the photos: it
// is then asked once more without them.
func Ask[T any](logger *slog.Logger, photos []llm.Image, ask func([]llm.Image) (T, error)) (T, error) {
	out, err := ask(photos)
	var api *llm.APIError
	if len(photos) > 0 && errors.As(err, &api) &&
		(api.Status == http.StatusBadRequest || api.Status == http.StatusRequestEntityTooLarge || api.Status == http.StatusUnprocessableEntity) {
		logger.Warn("the model refused the request; judging without the supplied photos", "err", err)
		return ask(nil)
	}
	return out, err
}
