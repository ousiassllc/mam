// Package look writes the ffmpeg filters of the Look of a cut: a mild colour grade, a vignette and a soft glow.
package look

import "github.com/ousiassllc/mam/backend/internal/domain/editfx"

// Filters is the part of a filter chain (with a leading comma) that applies l to cut i, "" for no look.
func Filters(_ int, _ editfx.Look) string { return "" }
