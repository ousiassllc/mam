// Package looktest renders synthetic footage through media.Tools.Render and reads regions of its frames, for the tests
// of the Look and the light of a cut.
package looktest

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/testenv"
)

// The size of the footage.
const (
	width  = 360
	height = 640
)

// Tools returns ffmpeg, or skips the test on a machine without it.
func Tools(t testing.TB) media.Tools {
	t.Helper()
	tools, err := media.Look()
	if err != nil {
		testenv.MissingFFmpeg(t, "ffmpeg / ffprobe are not installed")
	}
	return tools
}

// Source writes a 2 s still picture at 24 fps: a flat background of the colour, and over it what vf draws.
func Source(t testing.TB, tools media.Tools, background, vf string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "src.mp4")
	chain := "color=c=" + background + ":s=" + strconv.Itoa(width) + "x" + strconv.Itoa(height) + ":r=24:d=2,format=yuv420p"
	if vf != "" {
		chain += "," + vf
	}
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-y", "-f", "lavfi", "-i", chain, // #nosec G204 -- a test's own footage
		"-c:v", "libx264", "-crf", "10", "-pix_fmt", "yuv420p", path).CombinedOutput()
	require.NoError(t, err, string(out))
	return path
}

// Render renders the cuts at the size of the first one.
func Render(t testing.TB, tools media.Tools, cuts ...media.Cut) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "out.mp4")
	_, err := tools.Render(context.Background(), cuts, media.RenderOptions{}, dst)
	require.NoError(t, err)
	return dst
}

// Pixels are the RGB bytes of the region (ffmpeg crop "w:h:x:y") of frame n of the video.
func Pixels(t testing.TB, tools media.Tools, video string, n int, region string) []byte {
	t.Helper()
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-i", video, "-vf", // #nosec G204 -- a test's own video
		"select=eq(n\\,"+strconv.Itoa(n)+"),format=rgb24,crop="+region, "-frames:v", "1", "-f", "rawvideo", "-").Output()
	require.NoError(t, err)
	require.NotEmpty(t, out, "frame %d", n)
	return out
}

// RGB is the mean colour of the region of frame n.
func RGB(t testing.TB, tools media.Tools, video string, n int, region string) [3]float64 {
	t.Helper()
	var sum [3]float64
	px := Pixels(t, tools, video, n, region)
	for i, v := range px {
		sum[i%3] += float64(v)
	}
	for i := range sum {
		sum[i] /= float64(len(px) / 3)
	}
	return sum
}

// Luma is a brightness of the mean colour of the region of frame n.
func Luma(t testing.TB, tools media.Tools, video string, n int, region string) float64 {
	t.Helper()
	c := RGB(t, tools, video, n, region)
	return 0.299*c[0] + 0.587*c[1] + 0.114*c[2]
}

// Frames is the number of frames of the video.
func Frames(t testing.TB, tools media.Tools, video string) int {
	t.Helper()
	out, err := exec.Command(tools.FFmpegPath(), "-v", "error", "-i", video, "-vf", "scale=2:2,format=gray", "-f", "rawvideo", "-").Output() // #nosec G204 -- a test's own video
	require.NoError(t, err)
	return len(out) / 4
}
