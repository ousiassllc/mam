// Package hearing reads timing out of sound files with ffmpeg (local DSP, no AI API): where the speech of a line
// starts and ends, and the beats of a piece of music.
package hearing

import (
	"context"
	"regexp"
	"strconv"

	"github.com/ousiassllc/mam/backend/internal/media"
)

// Silence is what SpeechBounds calls silence: quieter than -40 dB for this long.
const (
	silenceNoise   = "-40dB"
	silenceSeconds = 0.05
	// edge is how close to an end of the file a silence has to reach to be its leading or trailing one.
	edge = 0.05
)

var silenceMark = regexp.MustCompile(`silence_(start|end): (-?[0-9.]+)`)

// SpeechBounds is where the sound of the file at path, seconds long, begins and ends: what is left of it without its
// leading and trailing silence. A file that is silent throughout keeps its whole length.
func SpeechBounds(ctx context.Context, t media.Tools, path string, seconds float64) (start, end float64, err error) {
	_, stderr, err := t.Listen(ctx, path, seconds, "-af", "silencedetect=noise="+silenceNoise+":d="+strconv.FormatFloat(silenceSeconds, 'f', -1, 64), "-f", "null", "-")
	if err != nil {
		return 0, 0, err
	}
	start, end = bounds(string(stderr), seconds)
	return start, end, nil
}

// bounds reads the silences silencedetect reported.
func bounds(log string, seconds float64) (start, end float64) {
	start, end = 0, seconds
	open := -1.0 // the start of a silence that has not ended yet
	for _, m := range silenceMark.FindAllStringSubmatch(log, -1) {
		v, err := strconv.ParseFloat(m[2], 64)
		if err != nil {
			continue
		}
		if m[1] == "start" {
			open = v
			continue
		}
		switch {
		case open >= 0 && open <= edge:
			start = v
		case open >= 0 && v >= seconds-edge:
			end = open
		}
		open = -1
	}
	if open > edge {
		end = open
	}
	if start >= end {
		return 0, seconds
	}
	return start, end
}
