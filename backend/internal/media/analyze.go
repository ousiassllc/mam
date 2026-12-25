package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Analyze plays seconds of the video src from start through filter (which ends in a metadata=print:file=- or the like) and returns what
// ffmpeg printed on stdout.
func (t Tools) Analyze(ctx context.Context, src string, start, seconds float64, filter string) ([]byte, error) {
	e, err := t.ready()
	if err != nil {
		return nil, err
	}
	at := func(v float64) string { return strconv.FormatFloat(v, 'f', 3, 64) }
	// The null muxer writes nothing; its output is the null device, not "-", so that no file of that name can come of it.
	stdout, stderr, err := run(ctx, e.limits().writeLimit(seconds), e.ffmpeg, "-v", "error", "-nostdin",
		"-ss", at(start), "-t", at(seconds), "-i", src, "-map", "0:v:0", "-vf", filter, "-f", "null", os.DevNull)
	if err != nil && ctx.Err() == nil && !errors.Is(err, ErrTimeout) {
		return nil, fmt.Errorf("ffmpeg: %w: %s", err, strings.TrimSpace(string(stderr)))
	}
	return stdout, err
}
