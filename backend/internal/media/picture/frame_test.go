package picture_test

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
	"github.com/ousiassllc/mam/backend/internal/media/picture"
)

func TestFrame_WithoutAnAreaIsTheFitOfTheCrop(t *testing.T) {
	for _, area := range []image.Rectangle{{}, image.Rect(0, 0, 1080, 1920)} {
		assert.Equal(t, picture.Fit(0, 720, 1280, 1080, 1920, ",MOVE"), picture.Frame(0, 720, 1280, 1080, 1920, editfx.Crop{}, ",MOVE", area))
	}
}

func TestFrame_AnAreaHoldsTheWholeCroppedAndMovingPictureOverItsBlur(t *testing.T) {
	got := picture.Frame(1, 720, 1280, 1080, 1920, editfx.Crop{Y: 0.1, W: 1, H: 0.8}, ",MOVE", image.Rect(0, 300, 1080, 1100))

	assert.Contains(t, got, "crop=720:1024:0:128,split=2")
	assert.Contains(t, got, "[fg1]scale=1080:800:force_original_aspect_ratio=decrease,setsar=1,MOVE[front1]")
	assert.Contains(t, got, "overlay=x=0+(1080-w)/2:y=300+(800-h)/2")
	assert.Contains(t, got, "scale=1080:1920,setsar=1[back1]", "the blur fills the frame")
}
