package editfx_test

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ousiassllc/mam/backend/internal/domain"
	"github.com/ousiassllc/mam/backend/internal/domain/editfx"
)

func TestTransitionTypes_EachHasItsXfadeAndUnknownOnesAreRefused(t *testing.T) {
	want := map[editfx.TransitionType]string{
		"cut": "cut", "fade": "fade", "fade_black": "fadeblack", "dissolve": "dissolve",
		"slide_left": "slideleft", "slide_right": "slideright", "slide_up": "slideup", "smooth_left": "smoothleft", "smooth_right": "smoothright",
		"fade_white": "fadewhite", "zoom_in": "zoomin", "hblur": "hblur", "cover_left": "coverleft",
	}
	got := map[editfx.TransitionType]string{}
	for _, tr := range editfx.TransitionTypes() {
		got[tr] = tr.XFade()
	}
	assert.Equal(t, want, got)
	assert.False(t, editfx.TransitionType("wipe_left").Valid())
	assert.Empty(t, editfx.TransitionType("wipe_left").XFade())
}

// timeline is a two-clip timeline whose second clip has the transition and the Motion.
func timeline(tr editfx.TransitionType, m editfx.Motion) domain.EditTimeline {
	clip := domain.EditClip{ShotID: "s", TakeID: "t", Out: 2, Transition: domain.Transition{Type: tr, Seconds: 0.3}, Motion: m}
	return domain.EditTimeline{Clips: []domain.EditClip{clip, clip}}
}

func TestNormalize_KeepsTheNewTransitionsAndRefusesUnknownOnes(t *testing.T) {
	for _, tr := range editfx.TransitionTypes() {
		got, err := timeline(tr, editfx.Motion{}).Normalize()

		require.NoError(t, err, tr)
		assert.Equal(t, tr, got.Clips[1].Transition.Type)
	}
	_, err := timeline("wipe_left", editfx.Motion{}).Normalize()
	assert.ErrorIs(t, err, domain.ErrInvalidTimeline)
}

func TestNormalize_Motion(t *testing.T) {
	got, err := timeline("cut", editfx.Motion{Type: editfx.MotionPushIn}).Normalize()
	require.NoError(t, err)
	assert.Equal(t, editfx.Motion{Type: editfx.MotionPushIn, Amount: editfx.DefaultMotionAmount, Easing: editfx.EasingSmooth}, got.Clips[0].Motion)

	got, err = timeline("cut", editfx.Motion{Type: editfx.MotionNone, Amount: 0.2, Easing: editfx.EasingLinear}).Normalize()
	require.NoError(t, err)
	assert.Equal(t, editfx.Motion{}, got.Clips[0].Motion, "none has one form")

	for name, m := range map[string]editfx.Motion{
		"unknown type":   {Type: "tilt"},
		"unknown easing": {Type: editfx.MotionPanLeft, Easing: "bounce"},
		"negative":       {Type: editfx.MotionPanLeft, Amount: -0.1},
		"too much":       {Type: editfx.MotionPanLeft, Amount: 0.31},
		"not a number":   {Type: editfx.MotionPanLeft, Amount: math.NaN()},
	} {
		_, err := timeline("cut", m).Normalize()
		assert.ErrorIs(t, err, domain.ErrInvalidTimeline, name)
	}
}

func TestTimeline_DataStoredBeforeMotionIsReadAndWrittenUnchanged(t *testing.T) {
	const stored = `{"clips":[{"shot_id":"s","take_id":"t","kind":"main","in_point":0,"out_point":2,"transition":{"type":"cut","seconds":0}}]}`
	var tl domain.EditTimeline
	require.NoError(t, json.Unmarshal([]byte(stored), &tl))

	got, err := tl.Normalize()
	require.NoError(t, err)
	b, err := json.Marshal(got)

	require.NoError(t, err)
	assert.JSONEq(t, stored, string(b))
}
