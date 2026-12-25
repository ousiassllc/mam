package picture_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/media/picture"
)

func TestFit_APictureOfTheFramesShapeIsOnlyScaled(t *testing.T) {
	// The 720x1280 Takes and the 941x1672 Keyframes of a 9:16 cut both have the frame's shape.
	for _, src := range [][2]int{{720, 1280}, {941, 1672}, {1080, 1920}} {
		got := picture.Fit(0, src[0], src[1], 1080, 1920, "")

		assert.Equal(t, "scale=1080:1920:force_original_aspect_ratio=decrease,pad=1080:1920:(ow-iw)/2:(oh-ih)/2", got, "%v", src)
	}
}

func TestFit_APictureOfAnotherShapeLiesOverItsBlurredCopy(t *testing.T) {
	for _, src := range [][2]int{{960, 960}, {1280, 720}, {720, 1600}} {
		got := picture.Fit(2, src[0], src[1], 1080, 1920, "")

		assert.Equal(t, "split=2[bg2][fg2];[bg2]scale=270:480:force_original_aspect_ratio=increase,crop=270:480,gblur=sigma=8,scale=1080:1920,setsar=1[back2];"+
			"[fg2]scale=1080:1920:force_original_aspect_ratio=decrease,setsar=1[front2];[back2][front2]overlay=(W-w)/2:(H-h)/2", got, "%v", src)
		assert.NotContains(t, got, "pad=", "no black bars")
	}
}

func TestFit_TheMoveGoesOnThePictureNotOnTheBackground(t *testing.T) {
	over := picture.Fit(0, 960, 960, 1080, 1920, ",perspective=MOVE")
	assert.Contains(t, over, "decrease,setsar=1,perspective=MOVE[front0]")
	assert.Equal(t, 1, strings.Count(over, "perspective"))

	same := picture.Fit(0, 720, 1280, 1080, 1920, ",perspective=MOVE")
	assert.Contains(t, same, "decrease,perspective=MOVE,pad=")
}

func TestMotionFilter(t *testing.T) {
	assert.Empty(t, picture.Motion{}.Filter(3, 24), "no Motion leaves the chain as it was")

	// 3 s at 24 fps: 72 frames, the progress runs 0..1 over 71 steps, eased by smoothstep.
	const eased = "(clip((in-1)/71,0,1)*clip((in-1)/71,0,1)*(3-2*clip((in-1)/71,0,1)))"
	push := picture.Motion{Kind: picture.PushIn, Amount: 0.1}.Filter(3, 24)
	assert.Contains(t, push, "W/(1+0.1000*"+eased+")")
	assert.Contains(t, push, ":interpolation=cubic:eval=frame")

	pull := picture.Motion{Kind: picture.PullOut, Amount: 0.12}.Filter(3, 24)
	assert.Contains(t, pull, "W/(1+0.1200*(1-"+eased+"))")

	right := picture.Motion{Kind: picture.PanRight, Amount: 0.1, Linear: true}.Filter(3, 24)
	assert.Contains(t, right, "x0='(W-W/(1+0.1000))*clip((in-1)/71,0,1)'", "linear: no smoothstep")
	assert.Contains(t, right, "y0='(H-H/(1+0.1000))/2'", "a pan moves along one axis")

	left := picture.Motion{Kind: picture.PanLeft, Amount: 0.1, Linear: true}.Filter(3, 24)
	assert.Contains(t, left, "x0='(W-W/(1+0.1000))*(1-clip((in-1)/71,0,1))'")
}
