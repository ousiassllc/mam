package hearing_test

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/hearing"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

func tools(t *testing.T) media.Tools {
	t.Helper()
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	return tools
}

func synth(t *testing.T, graph string, seconds float64) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.wav")
	require.NoError(t, tools(t).Synthesize(context.Background(), graph, seconds, path))
	return path
}

func TestSpeechBounds_LeaveOutTheLeadingAndTrailingSilenceButNotAPause(t *testing.T) {
	// silent 0-0.4, tone 0.4-1.0, pause 1.0-1.5, tone 1.5-2.2, silent 2.2-3.0
	path := synth(t, `aevalsrc='0.5*sin(2*PI*440*t)*(between(t,0.4,1.0)+between(t,1.5,2.2))':s=44100:d=3`, 3)

	start, end, err := hearing.SpeechBounds(context.Background(), tools(t), path, 3)

	require.NoError(t, err)
	assert.InDelta(t, 0.4, start, 0.02)
	assert.InDelta(t, 2.2, end, 0.02)
}

func TestSpeechBounds_ASilentFileKeepsItsLength(t *testing.T) {
	start, end, err := hearing.SpeechBounds(context.Background(), tools(t), synth(t, "anullsrc=r=44100:cl=mono:d=1", 1), 1)

	require.NoError(t, err)
	assert.Zero(t, start)
	assert.InDelta(t, 1.0, end, 1e-9)
}

func TestPeakDB_ReadsTheLoudestSample(t *testing.T) {
	peak, err := hearing.PeakDB(context.Background(), tools(t), synth(t, "aevalsrc='0.5*sin(2*PI*440*t)':s=44100:d=1", 1), 1)

	require.NoError(t, err)
	assert.InDelta(t, -6.0, peak, 0.3)
}

// clicks writes seconds of short bursts, one every 60/bpm seconds from offset, over a quiet hum.
func clicks(t *testing.T, bpm, offset, seconds float64) string {
	t.Helper()
	const rate = 22050
	data := make([]byte, 2*int(seconds*rate))
	period := 60 / bpm
	for i := range len(data) / 2 {
		at := float64(i) / rate
		v := 0.05 * math.Sin(2*math.Pi*110*at)
		if since := math.Mod(at-offset+period, period); at >= offset && since < 0.03 {
			v += 0.7 * math.Sin(2*math.Pi*1800*at) * (1 - since/0.03)
		}
		binary.LittleEndian.PutUint16(data[2*i:], uint16(int16(v*32767)))
	}
	path := filepath.Join(t.TempDir(), "clicks.wav")
	header := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00\x00\x02\x00\x10\x00data\x00\x00\x00\x00")
	binary.LittleEndian.PutUint32(header[4:], uint32(36+len(data)))
	binary.LittleEndian.PutUint32(header[24:], rate)
	binary.LittleEndian.PutUint32(header[28:], 2*rate)
	binary.LittleEndian.PutUint32(header[40:], uint32(len(data)))
	require.NoError(t, os.WriteFile(path, append(header, data...), 0o600))
	return path
}

func TestBeats_FindTheTempoAndPhaseOfTheMusic(t *testing.T) {
	for _, bpm := range []float64{100, 120, 128, 140} {
		beats, err := hearing.Beats(context.Background(), tools(t), clicks(t, bpm, 0.2, 12), 12)

		require.NoError(t, err)
		require.Greater(t, len(beats), 10, "%v BPM", bpm)
		period := 60 / bpm
		for _, b := range beats {
			off := math.Mod(b-0.2+period/2, period) - period/2
			assert.InDelta(t, 0, off, 0.04, "%v BPM: beat at %.3f s", bpm, b)
		}
		assert.InDelta(t, period, (beats[len(beats)-1]-beats[0])/float64(len(beats)-1), 0.005, "%v BPM", bpm)
	}
}

func TestBeats_ASoundWithoutABeatHasNone(t *testing.T) {
	for _, graph := range []string{"sine=frequency=220:duration=8", "anullsrc=r=44100:cl=mono:d=8", "anoisesrc=d=8:a=0.3:seed=1"} {
		beats, err := hearing.Beats(context.Background(), tools(t), synth(t, graph, 8), 8)

		require.NoError(t, err)
		assert.Empty(t, beats, graph)
	}
}
