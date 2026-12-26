package media

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Listen runs ffmpeg over the sound of src, which is about seconds long, with the output arguments and returns what it
// printed. Unlike Analyze it keeps the info log, where the audio filters that only report write.
func (t Tools) Listen(ctx context.Context, src string, seconds float64, output ...string) (stdout, stderr []byte, err error) {
	e, err := t.ready()
	if err != nil {
		return nil, nil, err
	}
	stdout, stderr, err = run(ctx, e.limits().writeLimit(seconds), e.ffmpeg, append([]string{"-hide_banner", "-nostats", "-nostdin", "-i", src, "-vn"}, output...)...)
	if err != nil && ctx.Err() == nil && !errors.Is(err, ErrTimeout) {
		return nil, nil, fmt.Errorf("ffmpeg: %w: %s", err, tail(string(stderr)))
	}
	return stdout, stderr, err
}

// Synthesize writes the sound of the lavfi source graph, which is seconds long, to dst as a 16-bit WAV.
func (t Tools) Synthesize(ctx context.Context, graph string, seconds float64, dst string) error {
	return t.write(ctx, dst, "wav", seconds, []string{"-f", "lavfi", "-i", graph, "-c:a", "pcm_s16le"})
}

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
