package look_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media"
	"github.com/ousiassllc/mam/backend/internal/media/look"
	"github.com/ousiassllc/mam/backend/internal/media/look/looktest"
)

func TestFilters_NoLookAddsNothing(t *testing.T) {
	assert.Empty(t, look.Filters(0, editfx.Look{}, ""))
	assert.Empty(t, look.Filters(0, editfx.Look{Tone: editfx.ToneWarm}, ""), "the tone is part of the colour grade")
}

func TestFilters_AppliesEachPartAtItsStrength(t *testing.T) {
	assert.Equal(t, ",eq=contrast=1.0250:saturation=1.0400,vignette=angle=0.1963", look.Filters(0, editfx.Look{Color: 0.5, Vignette: 0.5}, ""))
	assert.Equal(t, ",eq=contrast=1.0500:saturation=1.0800,format=yuv444p,format=gbrp,curves=r='0/0 0.5/0.4750 1/1':b='0/0 0.5/0.5250 1/1',format=yuv420p,setparams=colorspace=unknown",
		look.Filters(0, editfx.Look{Color: 1, Tone: editfx.ToneCool}, ""))
	assert.Equal(t, ",format=yuv444p,format=gbrp,split[lka3][lkb3];[lkb3]scale=iw/2:ih/2,colorlevels=rimin=0.60:gimin=0.60:bimin=0.60,gblur=sigma=6,scale=2*iw:2*ih[lkg3];[lka3][lkg3]blend=all_mode=screen:all_opacity=0.1750,format=yuv420p,setparams=colorspace=unknown",
		look.Filters(3, editfx.Look{Glow: 0.5}, ""), "the glow is screened in RGB, under labels of its cut")
}

// 360 wide is not a multiple of 16, the width at which a direct conversion to RGB lost the right edge.
func TestRender_TheLookKeepsTheRightEdge(t *testing.T) {
	tools := looktest.Tools(t)
	src := looktest.Source(t, tools, ground, "")
	const edge = "4:40:356:300"

	for name, l := range map[string]editfx.Look{"tone": {Color: 1, Tone: editfx.ToneWarm}, "glow": {Glow: 1}} {
		video := looktest.Render(t, tools, media.Cut{Path: src, End: 2, Look: l})

		assert.InDelta(t, 112, looktest.Luma(t, tools, video, 12, edge), 12, name)
	}
}

// The footage: a gray ground, a product coloured box in the middle and a white patch above it.
const (
	ground  = "0x707070"
	product = "drawbox=x=120:y=280:w=120:h=120:color=0xC0404A:t=fill,drawbox=x=130:y=120:w=100:h=60:color=white:t=fill"
	centre  = "40:40:160:320"
	corner  = "30:30:0:0"
	halo    = "60:6:150:183" // just under the white patch
	flat    = "30:30:165:480"
)

func TestRender_TheLookGradesDarkensTheCornersAndGlows(t *testing.T) {
	tools := looktest.Tools(t)
	src := looktest.Source(t, tools, ground, product)
	render := func(l editfx.Look) string {
		return looktest.Render(t, tools, media.Cut{Path: src, End: 2, Look: l})
	}
	plain := render(editfx.Look{})
	full := editfx.Look{Color: 1, Vignette: 1, Glow: 1, Tone: editfx.ToneWarm}
	graded := render(full)

	assert.Less(t, looktest.Luma(t, tools, graded, 12, corner), looktest.Luma(t, tools, plain, 12, corner)-10, "vignette")
	glow := render(editfx.Look{Glow: 1})
	assert.Greater(t, looktest.Luma(t, tools, glow, 12, halo), looktest.Luma(t, tools, plain, 12, halo)+3, "glow around the light")
	assert.InDelta(t, looktest.Luma(t, tools, plain, 12, corner), looktest.Luma(t, tools, glow, 12, corner), 2, "no glow far from it")
	warm, cool := render(editfx.Look{Color: 1, Tone: editfx.ToneWarm}), render(editfx.Look{Color: 1, Tone: editfx.ToneCool})
	redOverBlue := func(video string) float64 {
		c := looktest.RGB(t, tools, video, 12, flat)
		return c[0] - c[2]
	}
	assert.Greater(t, redOverBlue(warm), redOverBlue(plain)+4)
	assert.Less(t, redOverBlue(cool), redOverBlue(plain)-4)
	// The colour of the product survives the strongest look of either tone.
	want := looktest.RGB(t, tools, plain, 12, centre)
	cold := full
	cold.Tone = editfx.ToneCool
	for _, video := range []string{graded, render(cold)} {
		got := looktest.RGB(t, tools, video, 12, centre)
		for i := range want {
			assert.InDelta(t, want[i], got[i], 16, "channel %d", i)
		}
	}
	assert.Equal(t, looktest.Frames(t, tools, plain), looktest.Frames(t, tools, graded))
}

func TestRender_TheLookDoesNotColourTheTexts(t *testing.T) {
	tools := looktest.Tools(t)
	src := looktest.Source(t, tools, ground, "")
	cut := media.Cut{Path: src, End: 2, Caption: "HHHHHH"}
	plain := looktest.Render(t, tools, cut)
	cut.Look = editfx.Look{Color: 1, Vignette: 1, Glow: 1, Tone: editfx.ToneCool}
	graded := looktest.Render(t, tools, cut)

	const bottom = "360:160:0:480"
	before, after := looktest.Pixels(t, tools, plain, 12, bottom), looktest.Pixels(t, tools, graded, 12, bottom)
	white, moved := 0, 0
	for i := 0; i < len(before); i += 3 {
		if min(before[i], before[i+1], before[i+2]) < 250 {
			continue
		}
		white++
		if min(after[i], after[i+1], after[i+2]) < 244 || max(after[i], after[i+1], after[i+2])-min(after[i], after[i+1], after[i+2]) > 6 {
			moved++
		}
	}
	assert.Greater(t, white, 100, "the caption is drawn")
	assert.Less(t, moved, white/50, "white stays white")
}
