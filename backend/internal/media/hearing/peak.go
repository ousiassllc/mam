package hearing

import (
	"context"
	"errors"
	"regexp"
	"strconv"

	"github.com/ousiassllc/mam/backend/internal/media"
)

var maxVolume = regexp.MustCompile(`max_volume: (-?[0-9.]+) dB`)

// PeakDB is the loudest sample of the file at path, seconds long, in dBFS. media.ErrSilent when it has no sound.
func PeakDB(ctx context.Context, t media.Tools, path string, seconds float64) (float64, error) {
	_, stderr, err := t.Listen(ctx, path, seconds, "-af", "volumedetect", "-f", "null", "-")
	if err != nil {
		return 0, err
	}
	m := maxVolume.FindSubmatch(stderr)
	if m == nil {
		return 0, media.ErrSilent
	}
	v, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil {
		return 0, errors.Join(media.ErrSilent, err)
	}
	return v, nil
}
