package textel_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain/textel"
)

func TestNormalize_Animation(t *testing.T) {
	_, got, err := textel.Normalize("", []textel.Element{
		{Text: "a", Animation: textel.AnimationNone},
		{Text: "b", Animation: textel.AnimationPop, AnimationSeconds: 0.2, Start: 1, Duration: 0.5},
	}, 3)

	require.NoError(t, err)
	assert.Empty(t, got[0].Animation, "none is stored as no animation")
	assert.Equal(t, textel.AnimationPop, got[1].Animation)
	assert.Equal(t, []float64{0.2, 1, 0.5}, []float64{got[1].AnimationSeconds, got[1].Start, got[1].Duration})

	for name, e := range map[string]textel.Element{
		"unknown animation": {Text: "a", Animation: "spin"},
		"negative seconds":  {Text: "a", Animation: textel.AnimationFade, AnimationSeconds: -0.1},
		"too long":          {Text: "a", Animation: textel.AnimationFade, AnimationSeconds: textel.MaxAnimationSeconds + 0.1},
		"not a number":      {Text: "a", AnimationSeconds: math.NaN()},
	} {
		_, _, err := textel.Normalize("", []textel.Element{e}, 3)
		assert.Error(t, err, name)
	}
}

// Every block keeps the room its entrance moves in, so that a moving text stays in the safe area and off the others.
func TestLayout_ReservesTheRoomOfTheEntrance(t *testing.T) {
	sizes := map[string][2]int{"9:16": {1080, 1920}, "16:9": {1920, 1080}, "1:1": {1080, 1080}, "4:5": {1080, 1350}}
	for _, animation := range []textel.Animation{textel.AnimationSlideUp, textel.AnimationPop} {
		var elements []textel.Element
		for _, role := range textel.Roles() {
			for _, pos := range []textel.Position{textel.PositionTop, textel.PositionBottom} {
				if role == textel.RolePR && pos == textel.PositionBottom || role != textel.RolePR && pos == textel.PositionTop {
					continue
				}
				elements = append(elements, textel.Element{Role: role, Text: "今すぐ チェック\nしてね", Position: pos, Align: textel.AlignLeft, Animation: animation})
			}
		}
		for name, size := range sizes {
			w, h := size[0], size[1]
			safe := textel.SafeArea(w, h)

			blocks, fits := textel.Layout(elements, w, h, h)

			require.True(t, fits, "%s %s", animation, name)
			for i, b := range blocks {
				first, last := b.Lines[0].Baseline, b.Lines[len(b.Lines)-1].Baseline
				// The box of a line reaches from the baseline: size and the margin above, size/4 and the margin below.
				top, bottom := first-b.Size-b.Pad, last+b.Size/4+b.Pad
				if animation == textel.AnimationPop {
					top -= int(float64(b.Size) * (textel.PopPeakScale - 1))
					bottom += int(float64(b.Size/4) * (textel.PopPeakScale - 1))
				} else {
					require.Positive(t, b.Slide, "%s %s", animation, name)
					bottom += b.Slide
				}
				assert.GreaterOrEqual(t, top, b.Top, "%s %s %s", animation, name, b.Element.Role)
				assert.LessOrEqual(t, bottom, b.Bottom, "%s %s %s", animation, name, b.Element.Role)
				assert.GreaterOrEqual(t, b.Top, safe.Top)
				assert.LessOrEqual(t, b.Bottom, safe.Bottom)
				for _, other := range blocks[i+1:] {
					assert.True(t, b.Bottom <= other.Top || other.Bottom <= b.Top, "%s %s: blocks overlap", animation, name)
				}
			}
		}
	}
}

// The boxes of two lines of one element stay apart, however wide the margin of the role.
func TestLayout_KeepsTheBoxesOfTheLinesApart(t *testing.T) {
	for _, role := range textel.Roles() {
		blocks, fits := textel.Layout([]textel.Element{{Role: role, Text: "上の行\n下の行", Position: textel.PositionMiddle}}, 1080, 1920, 1920)

		require.True(t, fits)
		b := blocks[0]
		assert.GreaterOrEqual(t, b.Lines[1].Baseline-b.Lines[0].Baseline, b.Size*5/4+2*b.Pad, role)
	}
}
