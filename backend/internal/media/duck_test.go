package media_test

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

var meanVolume = regexp.MustCompile(`mean_volume: (-?[0-9.]+) dB`)

// The music (200 Hz) plays for 9 s and a line (3 kHz) from 3 s to 6 s: the music alone is measured through a low-pass.
func TestMaster_DucksTheMusicWhileALineIsSpokenAndReachesTheTargetLoudness(t *testing.T) {
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	ctx, dir := context.Background(), t.TempDir()
	music, line, dst := filepath.Join(dir, "music.wav"), filepath.Join(dir, "line.wav"), filepath.Join(dir, "mix.m4a")
	require.NoError(t, tools.Synthesize(ctx, "aevalsrc='0.1*sin(2*PI*200*t)':s=48000:d=9", 9, music))
	require.NoError(t, tools.Synthesize(ctx, "aevalsrc='0.25*sin(2*PI*3000*t)':s=48000:d=3", 3, line))

	loud, err := tools.Master(ctx, "", []media.Track{{Path: music, Music: true}, {Path: line, Start: 3, Speech: true}}, 9, -14, dst)

	require.NoError(t, err)
	assert.InDelta(t, -14.0, loud.Integrated, 1.5)
	musicAt := func(from float64) float64 {
		_, report, err := tools.Listen(ctx, dst, 9,
			"-af", "atrim=start="+strconv.FormatFloat(from, 'f', 1, 64)+":duration=1.5,lowpass=f=300,lowpass=f=300,lowpass=f=300,volumedetect", "-f", "null", "-")
		require.NoError(t, err)
		m := meanVolume.FindSubmatch(report)
		require.NotNil(t, m)
		level, err := strconv.ParseFloat(string(m[1]), 64)
		require.NoError(t, err)
		return level
	}
	before, under, after := musicAt(1), musicAt(4), musicAt(7)
	assert.Less(t, under, before-6, "the music is ducked under the line")
	assert.InDelta(t, before, after, 1.0, "and comes back when the line is over")
}
