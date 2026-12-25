package llm

import "encoding/base64"

// googleParts is the user parts of a request: the text, then the pictures and the sound.
func googleParts(req Request) []map[string]any {
	parts := []map[string]any{{"text": req.User}}
	for _, img := range req.Images {
		if img.Caption != "" {
			parts = append(parts, map[string]any{"text": img.Caption})
		}
		parts = append(parts, map[string]any{"inline_data": map[string]any{
			"mime_type": img.MimeType, "data": base64.StdEncoding.EncodeToString(img.Data),
		}})
	}
	for _, a := range req.Audio {
		if a.Caption != "" {
			parts = append(parts, map[string]any{"text": a.Caption})
		}
		parts = append(parts, map[string]any{"inline_data": map[string]any{
			"mime_type": a.MimeType, "data": base64.StdEncoding.EncodeToString(a.Data),
		}})
	}
	return parts
}
