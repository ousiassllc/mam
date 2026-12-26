package flare_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/flare"
	"github.com/ousiassllc/mam/backend/internal/media/look/looktest"
)

var kinds = []editfx.OverlayKind{editfx.OverlayLightLeak, editfx.OverlayBokeh, editfx.OverlaySparkle}

func spec(kind editfx.OverlayKind, intensity float64) flare.Spec {
	return flare.Spec{Overlay: editfx.Overlay{Kind: kind, Intensity: intensity}, Whole: true}
}

func TestFilters_NoLightAddsNothing(t *testing.T) {
	for name, s := range map[string]flare.Spec{
		"zero":      {},
		"none":      spec(editfx.OverlayNone, 1),
		"no window": {Overlay: editfx.Overlay{Kind: editfx.OverlayBokeh, Intensity: 1}},
	} {
		got, err := flare.Filters(t.TempDir(), 0, s, 360, 640, 24, 2)

		require.NoError(t, err, name)
		assert.Empty(t, got, name)
	}
}

func TestFilters_LaysAWindowAtEachCutPointUnderLabelsOfTheCut(t *testing.T) {
	s := spec(editfx.OverlayBokeh, 0.5)
	s.Whole, s.Head, s.Tail = false, true, true

	got, err := flare.Filters(t.TempDir(), 2, s, 360, 640, 24, 2)

	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(got, ",null[flm2_0];movie="), got)
	assert.Contains(t, got, "colorchannelmixer=aa=0.5000")
	assert.Contains(t, got, "fade=t=out:st=0.000000")
	assert.Contains(t, got, "fade=t=in:st=1.41", "the second window ends with the cut")
	assert.Equal(t, 2, strings.Count(got, "]overlay="), got)
	assert.Contains(t, got, "[flm2_1][fls2_1]overlay=")
}

func TestFilters_DrawsTheSameLightEveryTime(t *testing.T) {
	for _, kind := range kinds {
		draw := func() []byte {
			dir := t.TempDir()
			_, err := flare.Filters(dir, 0, spec(kind, 1), 360, 640, 24, 2)
			require.NoError(t, err)
			files, err := filepath.Glob(filepath.Join(dir, "*.png"))
			require.NoError(t, err)
			require.Len(t, files, 1)
			b, err := os.ReadFile(files[0])
			require.NoError(t, err)
			return b
		}

		assert.Equal(t, draw(), draw(), kind)
	}
}

const (
	ground = "0x404850"
	centre = "100:160:130:240"
)

// change is the mean difference of the brightness of the whole frame n of two videos.
func change(t *testing.T, tools media.Tools, a, b string, n int) float64 {
	t.Helper()
	x, y := looktest.Pixels(t, tools, a, n, "360:640:0:0"), looktest.Pixels(t, tools, b, n, "360:640:0:0")
	sum := 0
	for i := range x {
		sum += max(int(x[i])-int(y[i]), int(y[i])-int(x[i]))
	}
	return float64(sum) / float64(len(x))
}

func TestRender_EveryLightChangesTheEdgesAndLeavesTheCentre(t *testing.T) {
	tools := looktest.Tools(t)
	src := looktest.Source(t, tools, ground, "")
	plain := looktest.Render(t, tools, media.Cut{Path: src, End: 2})
	for _, kind := range kinds {
		t.Run(string(kind), func(t *testing.T) {
			lit := looktest.Render(t, tools, media.Cut{Path: src, End: 2, Overlay: spec(kind, 1)})
			faint := looktest.Render(t, tools, media.Cut{Path: src, End: 2, Overlay: spec(kind, 0.3)})

			strong, weak := change(t, tools, plain, lit, 24), change(t, tools, plain, faint, 24)
			assert.Greater(t, strong, 1.0)
			assert.Less(t, weak, strong*0.6, "the intensity is applied")
			assert.InDelta(t, looktest.Luma(t, tools, plain, 24, centre), looktest.Luma(t, tools, lit, 24, centre), 2, "the product stays clear")
			assert.Equal(t, looktest.Frames(t, tools, plain), looktest.Frames(t, tools, lit))
		})
	}
}

func TestRender_HeadAndTailLightOnlyTheEndsOfTheCut(t *testing.T) {
	tools := looktest.Tools(t)
	src := looktest.Source(t, tools, ground, "")
	plain := looktest.Render(t, tools, media.Cut{Path: src, End: 2})
	s := spec(editfx.OverlayLightLeak, 1)
	s.Whole, s.Head = false, true
	head := looktest.Render(t, tools, media.Cut{Path: src, End: 2, Overlay: s})
	s.Head, s.Tail = false, true
	tail := looktest.Render(t, tools, media.Cut{Path: src, End: 2, Overlay: s})
	s.Head = true
	both := looktest.Render(t, tools, media.Cut{Path: src, End: 2, Overlay: s})

	assert.Greater(t, change(t, tools, plain, head, 0), 5.0)
	assert.Less(t, change(t, tools, plain, head, 24), 0.5)
	assert.Less(t, change(t, tools, plain, head, 47), 0.5)
	assert.Less(t, change(t, tools, plain, tail, 0), 0.5)
	assert.Less(t, change(t, tools, plain, tail, 24), 0.5)
	assert.Greater(t, change(t, tools, plain, tail, 47), 5.0)
	assert.Greater(t, change(t, tools, plain, both, 0), 5.0)
	assert.Less(t, change(t, tools, plain, both, 24), 0.5)
	assert.Greater(t, change(t, tools, plain, both, 47), 5.0)
	assert.Equal(t, 48, looktest.Frames(t, tools, both))
}

// The work directory of a render lies under the user's temporary directory, whose name the filter graph must survive.
func TestRender_ReadsTheLightFromADirectoryWithAQuoteAndAColon(t *testing.T) {
	tools := looktest.Tools(t)
	src := looktest.Source(t, tools, ground, "")
	name := "it's [a], b; c"
	if runtime.GOOS != "windows" {
		name += ": d" // not a file name on Windows, where the drive letter brings the colon
	}
	dir := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.Mkdir(dir, 0o700))
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)

	lit := looktest.Render(t, tools, media.Cut{Path: src, End: 2, Overlay: spec(editfx.OverlayLightLeak, 1)})

	assert.Equal(t, 48, looktest.Frames(t, tools, lit))
}
